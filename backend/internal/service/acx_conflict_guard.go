package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

// Only the two HTTP Responses callers opt in. Evaluate after transport
// rewrites and progress reservation, so a new parent can never hit an old stop.
type acxAttemptKey struct{}

const ACXDuplicateConflict GatewayFailureReason = "acx_duplicate_conflict"

// Buffered responses may reuse a negative result, never a stream checkpoint.
func (s *OpenAIGatewayService) WithACXConflictIdentity(ctx context.Context, h http.Header, key *APIKey, model string) context.Context {
	scoped := s.WithACXProgress(ctx, h, key, model)
	scope, _ := scoped.Value(acxScopeKey{}).(acxScope)
	if scope.principal == "" {
		return ctx
	}
	return context.WithValue(scoped, acxScopeKey{}, acxScope{principal: keyedACX(scope.principal, "buffered/v1")})
}

type acxConflictAttempt struct {
	key  string
	stop *UpstreamFailoverError
}

func withACXConflictAttempt(req *http.Request) (*http.Request, *acxConflictAttempt) {
	var a acxConflictAttempt
	if scope, _ := req.Context().Value(acxScopeKey{}).(acxScope); scope.principal != "" {
		req = req.WithContext(context.WithValue(req.Context(), acxAttemptKey{}, &a))
	}
	return req, &a
}

func (s *OpenAIGatewayService) checkACXConflict(req *http.Request, account *Account) *UpstreamFailoverError {
	attempt, _ := req.Context().Value(acxAttemptKey{}).(*acxConflictAttempt)
	if attempt == nil || !s.acxRecoveryRequest(account, req) || req.GetBody == nil ||
		req.ContentLength <= 0 || req.ContentLength > 16<<20 || req.Header.Get("Content-Encoding") != "" {
		return nil
	}
	r, err := req.GetBody()
	if err != nil || r == nil {
		return nil
	}
	defer r.Close()
	var raw []byte
	if reader, ok := r.(*openAIReplayReader); ok {
		raw = reader.data
	} else {
		raw, err = io.ReadAll(io.LimitReader(r, req.ContentLength+1))
	}
	if err != nil || int64(len(raw)) != req.ContentLength {
		return nil
	}
	attempt.key = s.acxConflictKey(req.Context(), req, account, raw)
	attempt.stop = s.acxCaps.recentConflict(attempt.key)
	return attempt.stop
}

// A short negative cache of exact terminal refusals, never a response or
// a positive authorization. The principal includes user, key, group,
// model, explicit session and branch. No principal means no suppression.
func (s *OpenAIGatewayService) acxConflictKey(ctx context.Context, req *http.Request, a *Account, body []byte) string {
	scope, _ := ctx.Value(acxScopeKey{}).(acxScope)
	if scope.principal == "" || !s.acxRecoveryRequest(a, req) || a.ID <= 0 || a.ProxyID != nil || a.OpenAIRequestProxyEnabled() ||
		req.URL.Path != "/v1/responses" && req.URL.Path != "/responses" || req.URL.RawQuery != "" || req.URL.RawPath != "" ||
		len(req.Header.Values("Authorization")) != 1 || !strings.HasPrefix(req.Header.Get("Authorization"), "Bearer ") || len(body) == 0 || len(body) > 16<<20 ||
		req.Header.Get("Content-Encoding") != "" || ctx.Err() != nil {
		return ""
	}
	if gjson.GetBytes(body, "previous_response_id").Exists() || gjson.GetBytes(body, "conversation").Exists() {
		return ""
	}
	data, _ := json.Marshal([]any{"acx-conflict/v2", ctx.Value(acxConflictGenerationKey{}), a.ID, a.UpdatedAt.UnixNano(), a.Status, a.Schedulable, req.URL.String(), sha256.Sum256([]byte(req.Header.Get("Authorization"))), req.Header.Values("Session-Id"), req.Header.Values("Session_id"), req.Header.Values("X-Codex-Turn-State"), req.Header.Values("X-ACX-Progress-Scope"), req.Header.Values("X-ACX-Progress-Parent"), req.Header.Values(acxHistoryAck), sha256.Sum256(body)})
	return keyedACX(scope.principal, string(data))
}

func (a *acxCapabilityCache) noteConflict(key string, resp *http.Response, failure *UpstreamFailoverError) {
	if key == "" || resp == nil || resp.Request == nil || resp.Request.Header.Get(acxRecoveryVersionHeader) != "1" ||
		failure == nil || failure.StatusCode != 409 || failure.ClientErrorCode != "continuation_context_unavailable" ||
		failure.Recovery == nil || failure.Recovery.Version != 1 || failure.Recovery.Execution != "not_started" ||
		failure.Recovery.ReplaySafe || !failure.RecoveryReplayDenied || !openAIEncryptedJSONUnambiguous(failure.ResponseBody) {
		return
	}
	d := structuredUpstreamError(failure.ResponseBody).Get("details")
	// Membership and route filters can change as soon as an operator finishes
	// moving an account. Never let a history stop outlive the route denial.
	// A delayed delivery proof can arrive between attempts without changing
	// the body. Never cache missing/changed evidence as a permanent conflict.
	if d.Get("projection_refusal").Exists() || acxOwnerAccessRefusal(d) || d.Get("retryable").Type == gjson.True || (!failure.Recovery.AutomaticRetryExhausted && d.Get("retryable").Type != gjson.False) {
		return
	}
	reason := d.Get("message").Str
	if reason == "" {
		reason = d.Get("reason").Str
	}
	switch reason {
	case "continuation_nonportable_history", "continuation_readable_task_missing":
		if failure.HistoryClarification == "" {
			return
		}
	case "conflicting_context_tool_call", "continuation_nonportable_task_or_tool", "continuation_incomplete_tool_context":
	default:
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.conflicts == nil {
		a.conflicts = make(map[string]time.Time)
		a.clarifications = make(map[string]string)
	}
	if a.clarifications == nil {
		a.clarifications = make(map[string]string)
	}
	now := time.Now()
	if len(a.conflicts) >= 4096 {
		for k, until := range a.conflicts {
			if !now.Before(until) {
				delete(a.conflicts, k)
				delete(a.clarifications, k)
			}
		}
		if _, exists := a.conflicts[key]; !exists && len(a.conflicts) >= 4096 {
			return
		}
	}
	a.clarifications[key] = failure.HistoryClarification
	a.conflicts[key] = now.Add(30 * time.Second)
}

func (a *acxCapabilityCache) recentConflict(key string) *UpstreamFailoverError {
	if key == "" {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !time.Now().Before(a.conflicts[key]) {
		delete(a.conflicts, key)
		delete(a.clarifications, key)
		return nil
	}
	return &UpstreamFailoverError{
		HistoryClarification: a.clarifications[key], StatusCode: 409, ClientStatusCode: 409, ClientErrorCode: "continuation_context_unavailable",
		ClientMessage: "This exact history was just rejected. Provide the confirmed tool result or continue from the last verified progress. Do not repeat completed actions.",
		Scope:         GatewayFailureScopeRequest, NextAccountAction: NextAccountStop, SuppressAccountHealth: true,
		RequestScopedTransient: true, RecoveryReplayDenied: true, Reason: ACXDuplicateConflict,
	}
}
