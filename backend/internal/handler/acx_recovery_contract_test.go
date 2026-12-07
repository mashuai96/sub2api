package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func TestACXRecoveryFailoverExhaustedPreservesStatus(t *testing.T) {
	for _, status := range []int{429, 503, 504} {
		for _, stream := range []bool{false, true} {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			reason := service.GatewayFailureReason("acx_recovery_stop")
			code := "acx_upstream_wait_exhausted"
			if status == 429 {
				code = "account_rpm_limit_reached"
			}
			if status == 503 {
				reason = "acx_request_memory_capacity"
				code = "service_unavailable"
			}
			err := &service.UpstreamFailoverError{StatusCode: status, ClientStatusCode: status, ClientMessage: "bounded retry ended", Reason: reason, ResponseHeaders: http.Header{"Retry-After": {"2"}}}
			(&OpenAIGatewayHandler{}).handleFailoverExhausted(c, err, stream)
			if !strings.Contains(w.Body.String(), code) || (!stream && w.Code != status) {
				t.Fatalf("lost semantic status: %d %s", w.Code, w.Body)
			}
			if w.Header().Get("Retry-After") != "2" {
				t.Fatal("lost retry-after")
			}
		}
	}
}

func TestACXMemoryRetryZeroOneAndDeadline(t *testing.T) {
	for _, limit := range []int{0, 1, 10} {
		f := &service.UpstreamFailoverError{StatusCode: 503, Reason: "acx_request_memory_capacity", Scope: service.GatewayFailureScopeRequest,
			RequestScopedTransient: true, RetryableOnSameAccount: true, SameAccountRetryMax: 1, SameAccountRetryDeadline: time.Now().Add(time.Second), SameAccountRetryDelay: time.Millisecond, NextAccountAction: service.NextAccountStop}
		state := NewFailoverState(5, true)
		unscheduler := &mockTempUnscheduler{}
		if !(new(grokForbiddenFailoverBudget)).canRetry(f, 0) {
			t.Fatal("outer gate lost same-account-only retry")
		}
		want := FailoverContinue
		if limit == 0 {
			want = FailoverExhausted
		}
		if action := state.HandleFailoverError(t.Context(), unscheduler, 1373, service.PlatformOpenAI, limit, f); action != want {
			t.Fatalf("limit %d: %v", limit, action)
		}
		if state.HandleFailoverError(t.Context(), unscheduler, 1373, service.PlatformOpenAI, limit, f) != FailoverExhausted || len(unscheduler.calls) > 0 || state.SwitchCount != 0 || state.ForceCacheBilling {
			t.Fatal("memory retry multiplied or changed health/billing")
		}
		f.SameAccountRetryDelay = 2 * time.Second
		if sameAccountRetryAllowed(f, 0, limit) {
			t.Fatal("retry exceeded remaining deadline")
		}
	}
}

func TestACXAnthropicFailureKeepsCodeAndCommittedStatus(t *testing.T) {
	for _, status := range []int{400, 403, 429, 503, 504} {
		for _, committed := range []bool{false, true} {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
			if committed {
				c.Header("Content-Type", "text/event-stream")
				c.Writer.WriteHeaderNow()
			}
			f := &service.UpstreamFailoverError{StatusCode: status, ClientStatusCode: status, ClientErrorCode: "fixture_error", ClientMessage: "safe", Reason: "upstream_classified_response", ResponseHeaders: http.Header{"Retry-After": {"2"}}}
			(&OpenAIGatewayHandler{}).handleAnthropicFailoverExhausted(c, f, committed)
			if (!committed && w.Code != status) || (committed && w.Code != 200) || !strings.Contains(w.Body.String(), `"type":"error"`) || !strings.Contains(w.Body.String(), `"code":"fixture_error"`) {
				t.Fatal(status, committed, w.Code, w.Body.String())
			}
		}
	}
}

func TestACXRiskUnavailableNoOuterReplayAndPreservesHTTPOrSSE(t *testing.T) {
	for _, limit := range []int{0, 1, 10} {
		for _, stream := range []bool{false, true} {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			if stream {
				c.Header("Content-Type", "text/event-stream")
				c.Writer.WriteHeaderNow()
			}
			failure := &service.UpstreamFailoverError{StatusCode: 503, ClientStatusCode: 503,
				ClientMessage: "Risk control is temporarily unavailable; no violation was recorded. Retry later.",
				Reason:        "acx_risk_control_unavailable", Scope: service.GatewayFailureScopeRequest,
				NextAccountAction: service.NextAccountStop, RequestScopedTransient: true, ResponseHeaders: http.Header{"Retry-After": {"1"}}}
			unscheduler := &mockTempUnscheduler{}
			state := NewFailoverState(5, true)
			if action := state.HandleFailoverError(context.Background(), unscheduler, 1373, service.PlatformOpenAI, limit, failure); action != FailoverExhausted {
				t.Fatal("shared risk failure replayed", action)
			}
			if len(unscheduler.calls) != 0 || len(state.FailedAccountIDs) != 0 || state.SwitchCount != 0 || state.ForceCacheBilling || sameAccountRetryAllowed(failure, 0, limit) {
				t.Fatal("risk failure changed scheduling/retry/billing")
			}
			(&OpenAIGatewayHandler{}).handleFailoverExhausted(c, failure, stream)
			if !strings.Contains(w.Body.String(), "risk_control_unavailable") || strings.Contains(w.Body.String(), "PRIVATE") {
				t.Fatal("missing safe structured code", w.Body.String())
			}
			if stream {
				if w.Code != 200 || !strings.Contains(w.Body.String(), "response.failed") {
					t.Fatal("wrong committed SSE terminal", w.Code, w.Body.String())
				}
			} else if w.Code != 503 || w.Header().Get("Retry-After") != "1" {
				t.Fatal("JSON503 retry hint lost", w.Code)
			}
		}
	}
}
