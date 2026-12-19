package service

import (
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	acxRecoveryVersionHeader   = "X-ACX-Recovery-Version"
	acxRecoveryDeadlineHeader  = "X-ACX-Request-Deadline-Ms"
	openAIStartupRecoveryLimit = 60 * time.Second
)

// ACXRecoveryEvidence is advisory, and can only remove existing retry rights.
// It is not an authorization, ownership or idempotency proof.
type ACXRecoveryEvidence struct {
	Version                 int    `json:"version"`
	Execution               string `json:"execution"`
	ReplaySafe              bool   `json:"replay_safe"`
	AutomaticRetryExhausted bool   `json:"automatic_retry_exhausted"`
	RemainingMS             int64  `json:"remaining_ms"`
}

type openAIHTTPExecutionUnknown struct{ cause error }

// Internal adapters use this only for failures before their dispatch boundary.
type openAIHTTPNotDispatchedError struct{ cause error }

func (e *openAIHTTPNotDispatchedError) Error() string { return e.cause.Error() }
func (e *openAIHTTPNotDispatchedError) Unwrap() error { return e.cause }

func (e *openAIHTTPExecutionUnknown) Error() string {
	return "Upstream execution state is unknown; automatic replay stopped"
}
func (e *openAIHTTPExecutionUnknown) Unwrap() error { return e.cause }

func acxRecoveryV1DeniesReplay(body []byte) bool {
	f := &UpstreamFailoverError{}
	applyACXRecoveryV1(f, body)
	return f.RecoveryReplayDenied
}

func applyACXRecoveryV1(f *UpstreamFailoverError, body []byte) {
	if f == nil {
		return
	}
	value := structuredUpstreamError(body)
	raw := value.Get("details.recovery")
	if !raw.Exists() {
		return
	}
	root := gjson.ParseBytes(body)
	if hasDuplicateJSONObjectKeys(root) || hasDuplicateJSONObjectKeys(root.Get("response")) || hasDuplicateJSONObjectKeys(value) || hasDuplicateJSONObjectKeys(value.Get("details")) || hasDuplicateJSONObjectKeys(raw) {
		f.RecoveryReplayDenied = true
		return
	}
	version, execution := raw.Get("version"), raw.Get("execution")
	replay, exhausted, remaining := raw.Get("replay_safe"), raw.Get("automatic_retry_exhausted"), raw.Get("remaining_ms")
	validExecution := false
	if execution.Type == gjson.String {
		switch execution.String() {
		case "not_started", "possibly_started", "started", "completed", "unknown":
			validExecution = true
		}
	}
	valid := raw.IsObject() && version.Type == gjson.Number && version.Float() == 1 && validExecution &&
		(replay.Type == gjson.True || replay.Type == gjson.False) && (exhausted.Type == gjson.True || exhausted.Type == gjson.False) &&
		remaining.Type == gjson.Number && remaining.Float() == float64(remaining.Int()) && remaining.Int() >= 0 && remaining.Int() <= 86400000
	if !valid {
		f.RecoveryReplayDenied = true
		return
	}
	f.Recovery = &ACXRecoveryEvidence{Version: 1, Execution: execution.String(), ReplaySafe: replay.Bool(),
		AutomaticRetryExhausted: exhausted.Bool(), RemainingMS: remaining.Int()}
	if execution.String() != "not_started" || !replay.Bool() || exhausted.Bool() || remaining.Int() == 0 ||
		value.Get("details.automatic_retry_exhausted").Type == gjson.True || value.Get("details.retryable").Type == gjson.False {
		f.RecoveryReplayDenied = true
	}
}

func incomingACXDeadline(headers http.Header, current time.Time) time.Time {
	versions, deadlines := headers.Values(acxRecoveryVersionHeader), headers.Values(acxRecoveryDeadlineHeader)
	if len(versions) != 1 || versions[0] != "1" || len(deadlines) != 1 {
		return current
	}
	raw := deadlines[0]
	ms, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || ms <= 0 || strconv.FormatInt(ms, 10) != raw {
		return current
	}
	candidate := time.UnixMilli(ms)
	if candidate.Before(current) {
		return candidate
	}
	return current
}

func (s *OpenAIGatewayService) acxRecoveryRequest(a *Account, r *http.Request) bool {
	if !s.trustedACXAccount(a) || !sameACXOrigin(r, s.cfg.Gateway.ACXRecoveryOrigins) ||
		r.Method != http.MethodPost || !strings.HasSuffix(strings.TrimRight(r.URL.Path, "/"), "/responses") ||
		len(r.Header.Values(acxRecoveryVersionHeader)) != 1 || r.Header.Get(acxRecoveryVersionHeader) != "1" {
		return false
	}
	u, err := url.Parse(a.GetOpenAIBaseURL())
	return err == nil && u.Scheme == r.URL.Scheme && strings.EqualFold(u.Host, r.URL.Host)
}

// Internal hop metadata never leaks to native provider endpoints. Caller input
// and account header overrides cannot replace the request-local deadline.
func applyOpenAIRecoveryHeaders(req *http.Request, account *Account, deadline time.Time, origins ...string) *http.Request {
	copy := req.Clone(req.Context())
	stripACX(copy.Header)
	if account == nil || account.Platform != PlatformOpenAI || account.Type != AccountTypeAPIKey || copy.URL == nil ||
		copy.Method != http.MethodPost || !strings.HasSuffix(strings.TrimRight(copy.URL.Path, "/"), "/responses") || deadline.IsZero() {
		return copy
	}
	host := strings.ToLower(copy.URL.Hostname())
	if host == "api.openai.com" || host == "chatgpt.com" {
		return copy
	}
	allowed := false
	for _, origin := range origins {
		u, err := url.Parse(origin)
		if err != nil || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
			continue
		}
		if (u.Scheme == "http" || u.Scheme == "https") && u.Scheme == copy.URL.Scheme && strings.EqualFold(u.Host, copy.URL.Host) {
			allowed = true
			break
		}
	}
	if !allowed || !sameACXOrigin(copy, origins) {
		return copy
	}
	copy.Header.Set(acxRecoveryVersionHeader, "1")
	copy.Header.Set(acxRecoveryDeadlineHeader, strconv.FormatInt(deadline.UnixMilli(), 10))
	return copy
}

// ConstrainOpenAIRecovery runs before a handler's retry delay/selection. It
// never enables a retry and shares one deadline across account switches.
func ConstrainOpenAIRecovery(c *gin.Context, f *UpstreamFailoverError) {
	if c == nil || f == nil {
		return
	}
	applyACXRecoveryV1(f, f.ResponseBody)
	if f.Reason == "acx_request_memory_capacity" {
		v, _ := c.Get("subms_acx_memory_admission")
		if v != f || c.Request == nil || c.Request.Context().Err() != nil || c.Writer == nil || c.Writer.Written() || IsResponseCommitted(c) || f.RecoveryReplayDenied {
			f.RecoveryReplayDenied = true
			return
		}
		f.SameAccountRetryDelay += time.Duration(rand.IntN(150)+1) * time.Millisecond
		if deadline, ok := c.Request.Context().Deadline(); ok && !time.Now().Add(f.SameAccountRetryDelay).Before(deadline) {
			f.RecoveryReplayDenied = true
		}
	}
	value, ok := c.Get(openAIHTTPBudgetGinKey)
	budget, _ := value.(*openAIHTTPBudget)
	if !ok || budget == nil {
		return
	}
	budget.mu.Lock()
	defer budget.mu.Unlock()
	if f.Recovery != nil && !budget.startupDeadline.IsZero() {
		deadline := time.Now().Add(time.Duration(f.Recovery.RemainingMS) * time.Millisecond)
		if deadline.Before(budget.startupDeadline) {
			budget.startupDeadline = deadline
		}
	}
	delay := f.SameAccountRetryDelay
	if delay <= 0 {
		delay = 500 * time.Millisecond
	}
	if !budget.startupDeadline.IsZero() && !time.Now().Add(delay).Before(budget.startupDeadline) {
		f.RecoveryReplayDenied = true
	}
	select {
	case <-budget.progress:
		f.RecoveryReplayDenied = true
	default:
	}
}

func constrainUnprovenHTTPStreamReplay(c *gin.Context, account *Account, f *UpstreamFailoverError, payload []byte) {
	if c == nil || c.Request == nil || c.Request.Method != http.MethodPost || account == nil || account.Platform != PlatformOpenAI {
		return
	}
	applyACXRecoveryV1(f, payload)
	if f.RecoveryReplayDenied {
		return
	}
	// Old peers may explicitly reject admission before execution. Generic SSE
	// failures, EOF and missing output are not a safe retry proof.
	if len(payload) == 0 {
		f.RecoveryReplayDenied = true
		return
	}
	value := structuredUpstreamError(payload)
	code := value.Get("code").String()
	if code == "" {
		code = value.Get("type").String()
	}
	switch code {
	case "pool_rpm_limit_reached", "account_rpm_limit_reached", "rate_limit_reached", "rate_limit_exceeded", "insufficient_quota", "quota_exceeded", "usage_limit_reached", "model_not_found", "unsupported_model", "model_not_supported", "invalid_api_key":
		return
	case "service_unavailable":
		if structuredUpstreamError(payload).Get("details.reason").String() == "request_memory_capacity" {
			return
		}
	}
	f.RecoveryReplayDenied = true
}
