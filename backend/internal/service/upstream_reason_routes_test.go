//go:build unit

package service

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUpstreamReasonOpenAIHTTPEntrypoints(t *testing.T) {
	for _, path := range []string{"http", "compat", "passthrough"} {
		for _, reason := range []string{"content_blacklisted", "cc_request_modified", "audit_unavailable"} {
			t.Run(path+"/"+reason, func(t *testing.T) {
				status := 403
				if reason == "cc_request_modified" {
					status = 400
				}
				if reason == "audit_unavailable" {
					status = 503
				}
				raw := `{"error":{"reason":"` + reason + `","code":"cyber_policy","message":"context window exceeded; review request"}}`
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
				resp := &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(raw))}
				svc := &OpenAIGatewayService{}
				account := contractTestAccount()
				var err error
				switch path {
				case "http":
					_, err = svc.handleErrorResponse(t.Context(), resp, c, account, nil)
				case "compat":
					_, err = svc.handleCompatErrorResponse(resp, c, account, writeChatCompletionsError)
				default:
					err = svc.handleErrorResponsePassthrough(t.Context(), resp, c, account, nil, []byte(raw))
				}
				var f *UpstreamFailoverError
				require.ErrorAs(t, err, &f)
				require.Equal(t, upstreamReasonRejection, f.Reason)
				require.False(t, f.ShouldRetryNextAccount())
				require.False(t, f.ShouldReportAccountScheduleFailure())
				require.Nil(t, GetOpsCyberPolicy(c))
			})
		}
	}
}

func TestUpstreamReasonOpenAIStreamingEntrypoints(t *testing.T) {
	for _, path := range []string{"responses", "chat", "messages", "raw_chat"} {
		for _, partial := range []bool{false, true} {
			t.Run(path+"/partial="+map[bool]string{false: "false", true: "true"}[partial], func(t *testing.T) {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
				raw := `{"type":"error","error":{"reason":"conversation_context_error","code":"cyber_policy","message":"context window exceeded; clean history"}}`
				events := ""
				if partial {
					if path == "raw_chat" {
						events = `data: {"choices":[{"delta":{"content":"partial-answer"},"index":0}]}` + "\n\n"
					} else {
						events = "event: response.created\ndata: " + `{"type":"response.created","response":{"id":"resp_fixture","object":"response","status":"in_progress","model":"fixture","output":[]}}` + "\n\n" +
							"event: response.output_text.delta\ndata: " + `{"type":"response.output_text.delta","item_id":"msg_fixture","output_index":0,"content_index":0,"delta":"partial-answer"}` + "\n\n"
					}
				}
				events += "event: error\ndata: " + raw + "\n\n"
				resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(events))}
				account := contractTestAccount()
				svc := newOpenAIRejectedFieldTestService(&httpUpstreamRecorder{})
				var err error
				switch path {
				case "responses":
					_, err = svc.handleStreamingResponse(t.Context(), resp, c, account, time.Now(), "fixture", "fixture")
				case "chat":
					_, err = svc.handleChatStreamingResponse(resp, c, account, "fixture", "fixture", "fixture", time.Now(), 0)
				case "messages":
					_, err = svc.handleAnthropicStreamingResponse(resp, c, account, "fixture", "fixture", "fixture", time.Now())
				default:
					_, err = svc.streamRawChatCompletions(c, resp, account, "fixture", "fixture", "fixture", nil, nil, time.Now(), 0)
				}
				require.Error(t, err)
				var f *UpstreamFailoverError
				if errors.As(err, &f) {
					require.False(t, f.ShouldRetryNextAccount())
					WriteUpstreamReasonFailure(c, f, path, false)
				} else {
					require.True(t, IsOpenAIClassifiedTerminalError(err), err.Error())
				}
				require.Contains(t, rec.Body.String(), `"reason":"conversation_context_error"`)
				require.Nil(t, GetOpsCyberPolicy(c))
				require.False(t, svc.ReportOpenAIAccountScheduleResult(account, "fixture", false, nil, err))
				if partial {
					require.Contains(t, rec.Body.String(), "partial-answer")
				}
			})
		}
	}
}

func TestUpstreamReasonClaudeCodePassthroughIdentity(t *testing.T) {
	a := &Account{ID: 1, Platform: PlatformAnthropic, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fixture-only", "base_url": "https://relay.example.invalid"}, Extra: map[string]any{"anthropic_passthrough": true}}
	require.True(t, a.IsAnthropicPayloadPassthroughEnabled())
	body := []byte(`{"model":"claude-sonnet-4-6","system":[{"type":"text","text":"x-anthropic-billing-header: cc_version=2.1.0; cc_entrypoint=cli;"}],"metadata":{"user_id":"original-fixture-identity"},"messages":[{"role":"user","content":"Explain this fixture"}],"max_tokens":512}`)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
	for k, v := range map[string]string{"User-Agent": "claude-cli/2.1.0 (external, cli)", "X-App": "cli", "anthropic-beta": "claude-code-20250219", "anthropic-version": "2023-06-01"} {
		c.Request.Header.Set(k, v)
	}
	svc := &GatewayService{cfg: &config.Config{}}
	req, got, err := svc.buildUpstreamRequestAnthropicAPIKeyPassthrough(t.Context(), c, a, body, "fixture-token")
	require.NoError(t, err)
	require.Equal(t, body, got)
	wire, err := io.ReadAll(req.Body)
	require.NoError(t, err)
	require.Equal(t, body, wire)
	for k, v := range c.Request.Header {
		require.Equal(t, v[0], getHeaderRaw(req.Header, k), k)
	}
}

func TestUpstreamProbeGuardActualChunkedTrailer(t *testing.T) {
	for _, path := range []string{"messages", "chat", "responses", "raw_chat", "openai_responses"} {
		t.Run(path, func(t *testing.T) {
			wire := "event: message_start\ndata: " + `{"type":"message_start","message":{"id":"msg_fixture","type":"message","role":"assistant","model":"fixture","content":[],"usage":{"input_tokens":0,"output_tokens":0}}}` + "\n\n" +
				"event: content_block_start\ndata: " + `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}` + "\n\n" +
				"event: content_block_delta\ndata: " + `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Probe fixture; no model call."}}` + "\n\n" +
				"event: content_block_stop\ndata: " + `{"type":"content_block_stop","index":0}` + "\n\n" +
				"event: message_delta\ndata: " + `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":0}}` + "\n\n" +
				"event: message_stop\ndata: " + `{"type":"message_stop"}` + "\n\n"
			if path == "raw_chat" {
				wire = `data: {"id":"chat_fixture","choices":[{"index":0,"delta":{"content":"Probe fixture; no model call."}}]}` + "\n\n" + `data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":0,"completion_tokens":0}}` + "\n\ndata: [DONE]\n\n"
			}
			if path == "openai_responses" {
				wire = "event: response.output_text.delta\ndata: " + `{"type":"response.output_text.delta","item_id":"msg_fixture","output_index":0,"content_index":0,"delta":"Probe fixture; no model call."}` + "\n\nevent: response.completed\ndata: " + `{"type":"response.completed","response":{"id":"resp_fixture","status":"completed","model":"fixture","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Probe fixture; no model call."}]}],"usage":{"input_tokens":0,"output_tokens":0}}}` + "\n\n"
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				w.Header().Add("Trailer", "X-Sub2-Probe-Guard")
				w.Header().Add("Trailer", "X-Sub2-Probe-Rule")
				_, _ = io.WriteString(w, ": heartbeat\n\n")
				w.(http.Flusher).Flush()
				_, _ = io.WriteString(w, wire)
				w.Header().Set("X-Sub2-Probe-Guard", "blocked")
				w.Header().Set("X-Sub2-Probe-Rule", "fixture")
			}))
			defer srv.Close()
			client := srv.Client()
			client.Timeout = 5 * time.Second
			resp, err := client.Get(srv.URL)
			require.NoError(t, err)
			defer resp.Body.Close()
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			body := []byte(`{"model":"claude-sonnet-4-6","stream":true,"messages":[{"role":"user","content":"fixture"}],"max_tokens":64}`)
			if path == "responses" {
				body = []byte(`{"model":"claude-sonnet-4-6","stream":true,"input":"fixture"}`)
			}
			c.Request = httptest.NewRequest("POST", "/v1/"+path, strings.NewReader(string(body)))
			if path == "raw_chat" || path == "openai_responses" {
				finish := beginUpstreamProbeObservation(c, resp)
				svc := newOpenAIRejectedFieldTestService(&httpUpstreamRecorder{})
				if path == "raw_chat" {
					_, err = svc.streamRawChatCompletions(c, resp, contractTestAccount(), "fixture", "fixture", "fixture", nil, nil, time.Now(), 0)
				} else {
					_, err = svc.handleStreamingResponse(t.Context(), resp, c, contractTestAccount(), time.Now(), "fixture", "fixture")
				}
				finish()
			} else {
				a := quotaStreamAccount(path)
				svc, _, upstream := quotaStreamService(t, a)
				upstream.responses = []*http.Response{resp}
				switch path {
				case "messages":
					parsed, e := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
					require.NoError(t, e)
					_, err = svc.Forward(t.Context(), c, a, parsed)
				case "chat":
					_, err = svc.ForwardAsChatCompletions(t.Context(), c, a, body, nil)
				default:
					_, err = svc.ForwardAsResponses(t.Context(), c, a, body, nil)
				}
			}
			require.NoError(t, err)
			require.True(t, IsUpstreamProbeGuard(resp.Header), "trailer must be observed before billing")
			require.Equal(t, "blocked", rec.Result().Trailer.Get("X-Sub2-Probe-Guard"))
			require.NoError(t, (&GatewayService{}).RecordUsage(t.Context(), &RecordUsageInput{Result: &ForwardResult{UpstreamHeaders: resp.Header, ProbePenaltyEligible: true}}))
			require.NoError(t, (&OpenAIGatewayService{}).RecordUsage(t.Context(), &OpenAIRecordUsageInput{Result: &OpenAIForwardResult{UpstreamHeaders: resp.Header, ImageCount: 1}}))
		})
	}
}
