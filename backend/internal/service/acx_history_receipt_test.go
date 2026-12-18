//go:build unit

package service

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/stretchr/testify/require"
)

func TestJoint88Delivery(t *testing.T) {
	const id = "01930000-0000-7000-8000-000000000099"
	const payload = `{"stream":true,"input":[{"role":"user","content":"检查当前日志"}]}`
	for _, event := range []string{"success", "canceled", "notice", "no_flush", "other_id", "untrusted", "credential", "scope", "account", "branch", "missing_request", "rejected", "stale"} {
		t.Run(event, func(t *testing.T) {
			s, a, key := ms74Fixture()
			secret := "test-secret"
			branch := "main"
			makeRequest := func() (*http.Request, *requesttiming.Collector, func(*http.Response, error)) {
				cl := requesttiming.New(time.Now(), 0)
				ctx := requesttiming.With(context.Background(), cl)
				h := http.Header{"Session-Id": {"s"}, "Thread-Id": {branch}}
				ctx = s.WithACXHistoryIdentity(ctx, h, key, "text", []byte(payload), true)
				url := "http://acx.local:29007/v1/responses"
				if event == "untrusted" {
					url = "http://other.local/v1/responses"
				}
				req, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(payload))
				require.NoError(t, err)
				req.Header.Set("Authorization", "Bearer "+secret)
				req.Header.Set(acxHistoryAck, "1."+strings.Repeat("c", 64))
				req = applyOpenAIRecoveryHeaders(req, a, time.Now().Add(time.Minute), s.cfg.Gateway.ACXRecoveryOrigins...)
				done := s.prepareACXProgress(req, a)
				return req, cl, done
			}
			r, cl, done := makeRequest()
			if event == "untrusted" {
				require.Empty(t, r.Header.Get(acxHistoryAck))
				require.Empty(t, r.Header.Get(acxLocalAffinity))
				return
			}
			require.Equal(t, "1", r.Header.Get(acxHistoryAck))
			affinity := r.Header.Get(acxLocalAffinity)
			require.Len(t, affinity, 64)
			require.NotEqual(t, affinity, r.Header.Get("X-ACX-History-Scope"))
			before := s.acxConflictKey(r.Context(), r, a, []byte(payload))
			resp := &http.Response{StatusCode: 200, Request: r, Header: http.Header{}}
			resp.Header.Set("X-Codex2API-Request-ID", id)
			if event == "missing_request" {
				resp.Request = nil
			}
			if event == "rejected" {
				resp.StatusCode = 409
			}
			done(resp, nil)
			ctx := r.Context()
			requesttiming.Output(ctx, true, true, "completed")
			if event == "other_id" {
				requesttiming.Correlate(ctx, "", "wrong")
			}
			requesttiming.Outcome(ctx, "success", false)
			if event == "notice" {
				requesttiming.Outcome(ctx, "clarification_required", false)
			}
			if event != "no_flush" {
				requesttiming.TerminalFlushed(ctx, "response.completed")
			}
			cl.Finish(200, event == "canceled")
			switch event {
			case "credential":
				secret = "rotated"
			case "scope":
				key.UserID++
			case "account":
				a.ID++
			case "branch":
				branch = "child"
			case "stale":
				for k := range s.acxCaps.delivered.latest {
					require.Equal(t, "1", s.acxCaps.delivered.read(k, time.Now().Add(time.Hour)))
				}
			}
			next, _, _ := makeRequest()
			if event == "branch" || event == "account" || event == "credential" || event == "scope" {
				require.NotEqual(t, affinity, next.Header.Get(acxLocalAffinity))
			} else {
				require.Equal(t, affinity, next.Header.Get(acxLocalAffinity))
			}
			if event == "success" {
				require.Equal(t, "1.496b155995c3c9d1a609ec8c75d785ca87b00384601fd6e2f13e299006125a3a", next.Header.Get(acxHistoryAck))
				require.NotEqual(t, before, s.acxConflictKey(next.Context(), next, a, []byte(payload)))
			} else {
				require.Equal(t, "1", next.Header.Get(acxHistoryAck))
			}
		})
	}
}

func TestJoint88ExplicitID(t *testing.T) {
	for _, tc := range []struct {
		kind, body string
		header     http.Header
		alias      bool
	}{
		{"conversation", "{}", http.Header{"Conversation-Id": {"chat"}}, true},
		{"underscore", "{}", http.Header{"Session_id": {"session"}}, false},
		{"missing", "{}", nil, false},
		{"conflicting", "{}", http.Header{"Session-Id": {"a"}, "Session_id": {"b"}}, false},
		{"native", `{"previous_response_id":"resp_parent"}`, http.Header{"Session-Id": {"a"}}, false},
		{"cache", `{"prompt_cache_key":"original"}`, http.Header{"Session-Id": {"a"}}, false},
		{"conversation_ref", `{"conversation":"conv_a"}`, http.Header{"Session-Id": {"a"}}, false},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			s, a, key := ms74Fixture()
			ctx := requesttiming.With(context.Background(), requesttiming.New(time.Now(), 0))
			ctx = s.WithACXHistoryIdentity(ctx, tc.header, key, "text", []byte(tc.body), true)
			req, err := http.NewRequestWithContext(ctx, "POST", "http://acx.local:29007/v1/responses", strings.NewReader(tc.body))
			require.NoError(t, err)
			req.Header.Set("Authorization", "Bearer fixture")
			req = applyOpenAIRecoveryHeaders(req, a, time.Now().Add(time.Minute), s.cfg.Gateway.ACXRecoveryOrigins...)
			s.prepareACXProgress(req, a)
			require.Equal(t, tc.alias, req.Header.Get(acxLocalAffinity) != "")
			require.Empty(t, req.Header.Get("Session_id"))
			require.Empty(t, req.Header.Get("Session-Id"))
		})
	}
}
