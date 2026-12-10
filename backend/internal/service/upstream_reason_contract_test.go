//go:build unit

package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestUpstreamReasonContractHTTP(t *testing.T) {
	for reason, status := range map[string]int{"content_blocked": 403, "content_blacklisted": 403, "audit_unavailable": 503, "conversation_blocked": 400, "conversation_context_error": 400, "probe_blocked": 403, "cc_attribution_missing": 400, "cc_request_modified": 400, "cc_not_claude_code": 400, "cc_only_endpoint": 403, "future_restriction": 403, "future_context": 400, "future_transient": 503} {
		for _, protocol := range []string{"messages", "chat", "responses"} {
			t.Run(reason+"/"+protocol, func(t *testing.T) {
				raw := []byte(fmt.Sprintf(`{"error":{"type":"permission_error","code":"upstream_code","reason":%q,"message":"请修改内容后再试。 hash: abc123"}}`, reason))
				for _, account := range []*Account{nil, contractTestAccount(), {Platform: PlatformAnthropic, Type: AccountTypeAPIKey}} {
					failure := openAIClassifiedFailure(account, status, nil, raw)
					require.NotNil(t, failure)
					require.False(t, failure.ShouldRetryNextAccount())
					require.False(t, failure.RetryableOnSameAccount)
					require.False(t, failure.ShouldReportAccountScheduleFailure())
					require.True(t, failure.RecoveryReplayDenied)
					for _, heartbeat := range []bool{false, true} {
						rec := httptest.NewRecorder()
						c, _ := gin.CreateTestContext(rec)
						c.Request = httptest.NewRequest("POST", "/v1/"+protocol, nil)
						if heartbeat {
							c.Header("Content-Type", "text/event-stream")
							_, _ = c.Writer.WriteString(": ping\n\n")
							c.Writer.Flush()
						}
						require.True(t, WriteUpstreamReasonFailure(c, failure, protocol, heartbeat))
						if heartbeat {
							require.Equal(t, 200, rec.Code)
							require.Contains(t, rec.Body.String(), `"reason":"`+reason+`"`)
						} else {
							require.Equal(t, status, rec.Code)
							require.Equal(t, reason, gjson.GetBytes(rec.Body.Bytes(), "error.reason").String())
							if status == 503 {
								require.Equal(t, "30", rec.Header().Get("Retry-After"))
							} else {
								require.Equal(t, "false", rec.Header().Get("X-Should-Retry"))
							}
						}
						require.Contains(t, rec.Body.String(), "请修改内容后再试。 hash: abc123")
					}
				}
			})
		}
	}
	for _, tc := range []struct {
		status int
		body   string
	}{{401, `{"error":{"reason":"content_blocked","code":"API_KEY_DISABLED"}}`}, {403, `{"error":{"message":"content_blocked"}}`}, {403, `{"error":{"reason":42}}`}, {400, `{"error":{"reason":""}}`}, {403, `{"error":{"reason":"content_blocked"}`}} {
		require.Nil(t, upstreamReasonFailure(tc.status, nil, []byte(tc.body)))
	}
}

func TestUpstreamReasonContractRealAnthropicForwardNoRetry(t *testing.T) {
	for _, endpoint := range []string{"messages", "chat", "responses"} {
		for _, stream := range []bool{false, true} {
			for _, heartbeat := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/stream=%t/heartbeat=%t", endpoint, stream, heartbeat), func(t *testing.T) {
					account := quotaStreamAccount(endpoint)
					svc, repo, upstream := quotaStreamService(t, account)
					raw := `{"type":"error","error":{"type":"invalid_request_error","code":"request_rejected","reason":"conversation_context_error","message":"thinking signature quota: clean conversation"}}`
					response := &http.Response{StatusCode: 400, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(raw))}
					if stream {
						response.StatusCode = 200
						response.Header.Set("Content-Type", "text/event-stream")
						response.Body = io.NopCloser(strings.NewReader("event: error\ndata: " + raw + "\n\n"))
					}
					upstream.responses = []*http.Response{response}
					body := []byte(`{"model":"claude-sonnet-4-6","stream":true,"messages":[{"role":"user","content":"Explain the test fixture."}]}`)
					if endpoint == "responses" {
						body = []byte(`{"model":"claude-sonnet-4-6","stream":true,"input":"Explain the fixture."}`)
					}
					rec := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(rec)
					c.Request = httptest.NewRequest("POST", "/v1/"+endpoint, strings.NewReader(string(body)))
					if heartbeat {
						c.Header("Content-Type", "text/event-stream")
						_, _ = c.Writer.WriteString(": ping\n\n")
						c.Writer.Flush()
					}
					var err error
					switch endpoint {
					case "messages":
						parsed, e := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
						require.NoError(t, e)
						_, err = svc.Forward(c.Request.Context(), c, account, parsed)
					case "chat":
						_, err = svc.ForwardAsChatCompletions(c.Request.Context(), c, account, body, nil)
					default:
						_, err = svc.ForwardAsResponses(c.Request.Context(), c, account, body, nil)
					}
					require.Error(t, err)
					require.Equal(t, 1, upstream.callCount)
					var failure *UpstreamFailoverError
					if errors.As(err, &failure) {
						require.False(t, failure.ShouldRetryNextAccount())
						WriteUpstreamReasonFailure(c, failure, endpoint, heartbeat)
					}
					require.Contains(t, rec.Body.String(), `"reason":"conversation_context_error"`)
					require.Empty(t, repo.writes, "request rejection must not mutate account health")
				})
			}
		}
	}
}

func TestUpstreamReasonPeekRestoresUnmatchedBody(t *testing.T) {
	for _, body := range []string{`{"error":{"message":"balance low"}}`, strings.Repeat("x", 300<<10), `{"error":{"reason":"content_blocked"}`} {
		resp := &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader(body))}
		_ = peekUpstreamReasonFailure(resp)
		got, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, body, string(got))
	}
}

func TestUpstreamProbeGuardHeadersTrailersAndNoBilling(t *testing.T) {
	for _, trailer := range []bool{false, true} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
		resp := &http.Response{Header: make(http.Header), Trailer: make(http.Header)}
		if trailer {
			resp.Trailer["X-Sub2-Probe-Guard"] = nil
			resp.Trailer["X-Sub2-Probe-Rule"] = nil
		} else {
			resp.Header.Set("X-Sub2-Probe-Guard", "blocked")
			resp.Header.Set("X-Sub2-Probe-Rule", "fixture")
		}
		finish := beginUpstreamProbeObservation(c, resp)
		if trailer {
			_, _ = c.Writer.WriteString(": ping\n\n")
			c.Writer.Flush()
			resp.Trailer.Set("X-Sub2-Probe-Guard", "blocked")
			resp.Trailer.Set("X-Sub2-Probe-Rule", "fixture")
		}
		finish()
		require.True(t, IsUpstreamProbeGuard(resp.Header))
		if trailer {
			require.Equal(t, "blocked", rec.Result().Trailer.Get("X-Sub2-Probe-Guard"))
		} else {
			require.Equal(t, "blocked", rec.Header().Get("X-Sub2-Probe-Guard"))
		}
		// Nil billing dependencies deliberately panic if execution reaches any debit.
		require.NoError(t, (&GatewayService{}).RecordUsage(t.Context(), &RecordUsageInput{Result: &ForwardResult{UpstreamHeaders: resp.Header, ProbePenaltyEligible: true}}))
		require.NoError(t, (&OpenAIGatewayService{}).RecordUsage(t.Context(), &OpenAIRecordUsageInput{Result: &OpenAIForwardResult{UpstreamHeaders: resp.Header, ImageCount: 1}}))
	}
}

func TestUpstreamReasonSanitizedSSEPreservesUsageAndReason(t *testing.T) {
	raw := []byte(`{"type":"response.failed","response":{"id":"r_fixture","output":[{"text":"partial"}],"usage":{"input_tokens":10},"error":{"reason":"content_blacklisted","code":"content_policy_violation","message":"Revise input"}}}`)
	out, changed := sanitizeClassifiedStreamError(nil, raw, "response.failed")
	require.True(t, changed)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(out, &decoded))
	require.Equal(t, "content_blacklisted", gjson.GetBytes(out, "response.error.reason").String())
	require.Equal(t, int64(10), gjson.GetBytes(out, "response.usage.input_tokens").Int())
	require.Contains(t, string(out), "partial")
}
