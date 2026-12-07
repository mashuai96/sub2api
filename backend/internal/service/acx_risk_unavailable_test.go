package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestACXRiskUnavailableExactContract(t *testing.T) {
	for _, reason := range []string{"service_busy", "transport_error", "deadline_exceeded", ""} {
		for _, nested := range []bool{false, true} {
			e := `{"code":"risk_control_unavailable","type":"server_error","details":{"scope":"gateway","failure_reason":"` + reason + `","automatic_retry_exhausted":true}}`
			body := `{"error":` + e + `}`
			if nested {
				body = `{"type":"response.failed","response":{"error":` + e + `}}`
			}
			f := newOpenAIUpstreamFailoverError(503, http.Header{"Retry-After": {"2"}}, []byte(body), "", true)
			if f.RetryableOnSameAccount || f.ShouldRetryNextAccount() || f.ShouldReportAccountScheduleFailure() || !f.SameAccountRetryOnly() || f.SameAccountRetryMax != 0 || f.ClientStatusCode != 503 {
				t.Fatalf("risk saturation replayed or penalized: %+v", f)
			}
			status, code, message, ok := f.ACXRecoveryClientResponse()
			if !ok || status != 503 || code != "risk_control_unavailable" || !strings.Contains(message, "no violation") {
				t.Fatal("public contract lost")
			}
			if f.ResponseHeaders.Get("Retry-After") != "2" {
				t.Fatal("retry hint lost")
			}
			s := &OpenAIGatewayService{}
			a := &Account{ID: 1373, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
			if s.handleOpenAIAccountUpstreamError(context.Background(), a, 503, nil, []byte(body)) {
				t.Fatal("risk service failure cooled channel")
			}
			if status, disable := s.handleOpenAIStreamTerminalAccountSideEffectsWithContext(context.Background(), a, []byte(body), "", nil); status != 503 || disable {
				t.Fatal("stream failure penalized channel")
			}
		}
	}
	legacy := acxRiskUnavailableFailure(503, nil, []byte(`{"error":{"code":"risk_control_unavailable","message":"Risk control unavailable"}}`))
	if legacy == nil || legacy.ResponseHeaders.Get("Retry-After") != "1" {
		t.Fatal("legacy structured code missing")
	}
}

func TestACXRiskUnavailableSSEAndBufferedSSEKeepStructuredStop(t *testing.T) {
	for _, kind := range []string{"error", "response.failed"} {
		for _, passthrough := range []bool{false, true} {
			t.Run(kind+"/"+map[bool]string{true: "passthrough", false: "converted"}[passthrough], func(t *testing.T) {
				message := "Risk control is temporarily unavailable; no violation was recorded. Retry later."
				e := `{"code":"risk_control_unavailable","type":"server_error","message":"` + message + `"}`
				payload := []byte(`{"type":"error","status":503,"error":` + e + `}`)
				if kind == "response.failed" {
					payload = []byte(`{"type":"response.failed","response":{"error":` + e + `}}`)
				}
				if !openAIStreamErrorEventShouldFailover(payload, message) || !openAIStreamFailedEventShouldFailover(payload, message) {
					t.Fatal("code lost to no-violation keyword")
				}
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				a := &Account{ID: 1373, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
				s := &OpenAIGatewayService{}
				resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: " + string(payload) + "\n\n"))}
				f := s.nonStreamingTerminalFailureFailover(c, resp, a, passthrough, kind, payload, message)
				if f == nil || f.RetryableOnSameAccount || f.ShouldRetryNextAccount() || f.ClientStatusCode != 503 || f.Reason != "acx_risk_control_unavailable" {
					t.Fatal("buffered SSE lost stop/503 contract", f)
				}
				var err error
				wire := sseTerminalBody(kind, string(payload))
				if passthrough {
					_, err = s.handlePassthroughSSEToJSON(resp, c, a, wire, "fixture", "fixture")
				} else {
					_, err = s.handleSSEToJSON(resp, c, a, wire, "fixture", "fixture")
				}
				if !errors.As(err, &f) || f.ClientStatusCode != 503 || f.ShouldRetryNextAccount() || c.Writer.Written() {
					t.Fatal("SSE-to-JSON lost structured refusal", err, w.Code)
				}
			})
		}
	}
}

func TestACXRiskUnavailableDoesNotChangePolicyOrUnstructuredErrors(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{
		{503, `{"error":{"message":"risk_control_unavailable"}}`},
		{403, `{"error":{"code":"risk_control_unavailable"}}`},
		{403, `{"error":{"code":"risk_review_unavailable","type":"permission_error"}}`},
		{403, `{"error":{"code":"policy_blocked","type":"permission_error"}}`},
		{503, `{"error":{"code":"service_busy"}}`},
		{503, `{"input":{"error":{"code":"risk_control_unavailable"}}}`},
	} {
		if acxRiskUnavailableFailure(tc.status, nil, []byte(tc.body)) != nil {
			t.Fatal("unrelated response reclassified", tc)
		}
	}
}

func TestACXRiskUnavailableNonFailoverHTTPPathsDoNotMapTo502(t *testing.T) {
	for _, compat := range []bool{false, true} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		body := `{"error":{"code":"risk_control_unavailable","message":"PRIVATE_UPSTREAM_TEXT"}}`
		resp := &http.Response{StatusCode: 503, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
		s := &OpenAIGatewayService{}
		a := &Account{ID: 1373, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
		var err error
		if compat {
			_, err = s.handleCompatErrorResponse(resp, c, a, func(*gin.Context, int, string, string) { t.Error("generic writer used") })
		} else {
			_, err = s.handleErrorResponse(t.Context(), resp, c, a, nil)
		}
		var f *UpstreamFailoverError
		if !errors.As(err, &f) || f.ClientStatusCode != 503 || f.RetryableOnSameAccount || f.ShouldRetryNextAccount() || c.Writer.Written() {
			t.Fatal("503 fell into generic error mapping", err, w.Code, w.Body.String())
		}
		if strings.Contains(f.ClientMessage, "PRIVATE") {
			t.Fatal("untrusted upstream text leaked")
		}
	}
}
