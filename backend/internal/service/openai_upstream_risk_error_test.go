//go:build unit

package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func riskRelay403Body(code string) string {
	return fmt.Sprintf(`{"error":{"code":%q,"type":"permission_error","message":"Risk review rejected this request","details":{"retryable":false,"reason":"private-rule"}},"input":"private-prompt"}`, code)
}

func TestOpenAIRiskRelay403NeverRetries(t *testing.T) {
	svc := &OpenAIGatewayService{}
	for _, code := range []string{"policy_blocked", "risk_review_unavailable"} {
		for _, pool := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/pool=%t", code, pool), func(t *testing.T) {
				account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
					Credentials: map[string]any{"pool_mode": pool}}
				body := []byte(riskRelay403Body(code))
				require.False(t, svc.shouldFailoverOpenAIUpstreamResponse(account, http.StatusForbidden, "", body))
				require.False(t, shouldFailoverOpenAIPassthroughResponse(account, http.StatusForbidden, body))
			})
		}
	}
}

func TestOpenAIRiskRelay403PreservesClientError(t *testing.T) {
	for _, code := range []string{"policy_blocked", "risk_review_unavailable"} {
		for _, path := range []string{"/responses", "/v1/responses", "/v1/chat/completions", "/v1/messages", "/v1/responses/compact"} {
			for _, streamStarted := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/stream=%t", code, path, streamStarted), func(t *testing.T) {
					svc := &OpenAIGatewayService{cfg: &config.Config{}}
					account := &Account{ID: 551, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
					c, rec := newOpenAIUpstreamErrorTestContext(t)
					c.Request.URL.Path = path
					c.Header("Retry-After", "5")
					if streamStarted {
						c.Header("Content-Type", "text/event-stream")
						_, err := c.Writer.WriteString(": heartbeat\n\n")
						require.NoError(t, err)
						c.Writer.Flush()
					}
					body := riskRelay403Body(code)
					resp := newOpenAIUpstreamErrorResponse(http.StatusForbidden, body)
					var err error
					switch {
					case strings.HasSuffix(path, "/compact"):
						err = svc.handleErrorResponsePassthrough(context.Background(), resp, c, account, nil, []byte(body))
					case strings.HasSuffix(path, "/messages"):
						_, err = svc.handleCompatErrorResponse(resp, c, account, writeAnthropicError)
					case strings.HasSuffix(path, "/chat/completions"):
						_, err = svc.handleCompatErrorResponse(resp, c, account, writeChatCompletionsError)
					default:
						_, err = svc.handleErrorResponse(context.Background(), resp, c, account, nil)
					}
					require.Error(t, err)
					var failover *UpstreamFailoverError
					require.False(t, errors.As(err, &failover))
					require.True(t, IsResponseCommitted(c))
					require.Nil(t, GetOpsCyberPolicy(c), "relay review failures must not become local violations or bans")
					require.NotContains(t, rec.Body.String(), "private-rule")
					require.NotContains(t, rec.Body.String(), "private-prompt")
					if !streamStarted {
						require.Equal(t, http.StatusForbidden, rec.Code)
						require.Equal(t, code, gjson.Get(rec.Body.String(), "error.code").String())
						require.Equal(t, "permission_error", gjson.Get(rec.Body.String(), "error.type").String())
						require.Equal(t, "Risk review rejected this request", gjson.Get(rec.Body.String(), "error.message").String())
						require.Equal(t, "false", gjson.Get(rec.Body.String(), "error.details.retryable").Raw)
						require.Empty(t, rec.Header().Get("Retry-After"))
						if strings.HasSuffix(path, "/messages") {
							require.Equal(t, "error", gjson.Get(rec.Body.String(), "type").String())
						}
					} else {
						require.Equal(t, http.StatusOK, rec.Code, "committed headers cannot be changed")
						require.Contains(t, rec.Body.String(), code)
						event, ok := GetOpsStreamError(c)
						require.True(t, ok)
						require.Equal(t, http.StatusForbidden, event.IntendedStatus)
						require.Equal(t, code, event.Code)
						if strings.Contains(path, "/responses") {
							require.Contains(t, rec.Body.String(), "event: response.failed")
						} else {
							require.Contains(t, rec.Body.String(), "event: error")
						}
					}
				})
			}
		}
	}
}

func TestOpenAIRiskRelay403NeverPenalizesAccount(t *testing.T) {
	for _, code := range []string{"policy_blocked", "risk_review_unavailable"} {
		for _, accountType := range []string{AccountTypeAPIKey, AccountTypeOAuth} {
			t.Run(code+"/"+accountType, func(t *testing.T) {
				h := newOpenAI403TestHarness(t, 991, 1, 2, 3, 4)
				h.account.Type = accountType
				h.account.Credentials = map[string]any{"custom_error_codes_enabled": true,
					"custom_error_codes": []any{float64(http.StatusForbidden)}}
				svc := &OpenAIGatewayService{rateLimitService: h.svc}
				body := riskRelay403Body(code)
				for range openAI403DisableThreshold + 1 {
					require.Equal(t, ErrorPolicySkipped, h.svc.CheckErrorPolicy(context.Background(), h.account, http.StatusForbidden, []byte(body)))
					require.False(t, h.handle(body))
					require.False(t, svc.handleOpenAIAccountUpstreamError(context.Background(), h.account, http.StatusForbidden, nil, []byte(body), "gpt-test"))
				}
				h.requireNoAccountPenalty(t)
				require.False(t, svc.isOpenAIAccountRuntimeBlocked(h.account))
			})
		}
	}
}

func TestOpenAIRiskRelay403RequiresExplicitEnvelope(t *testing.T) {
	for _, body := range []string{
		`{"error":{"type":"authentication_error","code":"policy_blocked"}}`,
		`{"error":{"type":"permission_error","code":"account_deactivated","message":"policy_blocked"}}`,
		`{"error":{"type":"permission_error","message":"risk_review_unavailable"}}`,
		`{"error":{"type":"permission_error","code":"policy_blocked_suffix"}}`,
		`{"error":{"type":"permission_error","code":"account_deactivated"},"input":{"error":{"type":"permission_error","code":"policy_blocked"}}}`,
		`{"error":{"type":"permission_error","code":"policy_blocked"}`,
	} {
		require.False(t, isOpenAIUpstreamRiskRejection(http.StatusForbidden, []byte(body)), body)
	}
	for _, status := range []int{200, 400, 401, 429, 500, 502, 503} {
		require.False(t, isOpenAIUpstreamRiskRejection(status, []byte(riskRelay403Body("policy_blocked"))))
	}
	svc := &OpenAIGatewayService{}
	account := rawChatCompletionsTestAccount()
	ordinary := []byte(`{"error":{"type":"permission_error","code":"account_deactivated","message":"Account disabled"}}`)
	require.True(t, svc.shouldFailoverOpenAIUpstreamResponse(account, http.StatusForbidden, "", ordinary))
	c, rec := newOpenAIUpstreamErrorTestContext(t)
	_, err := svc.handleErrorResponse(context.Background(), newOpenAIUpstreamErrorResponse(http.StatusForbidden, string(ordinary)), c, account, nil)
	require.Error(t, err)
	var failover *UpstreamFailoverError
	require.ErrorAs(t, err, &failover, "a genuine account denial must keep its failover behavior")
	require.Equal(t, http.StatusForbidden, failover.StatusCode)
	require.Empty(t, rec.Body.String())
}

func TestOpenAIRiskRelay403Forward(t *testing.T) {
	for _, code := range []string{"policy_blocked", "risk_review_unavailable"} {
		for _, passthrough := range []bool{false, true} {
			for _, stream := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/passthrough=%t/stream=%t", code, passthrough, stream), func(t *testing.T) {
					body := []byte(fmt.Sprintf(`{"model":"gpt-5.4","instructions":"test","input":"hello","stream":%t}`, stream))
					c, rec := newOpenAIUpstreamErrorTestContext(t)
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
					upstream := &httpUpstreamRecorder{resp: newOpenAIUpstreamErrorResponse(http.StatusForbidden, riskRelay403Body(code))}
					svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
					account := rawChatCompletionsTestAccount()
					account.Credentials["pool_mode"] = true
					account.Extra = map[string]any{"openai_passthrough": passthrough}
					_, err := svc.Forward(context.Background(), c, account, body)
					require.Error(t, err)
					var failover *UpstreamFailoverError
					require.False(t, errors.As(err, &failover), "handler must not receive a retry/failover sentinel")
					require.Len(t, upstream.requests, 1)
					require.Equal(t, http.StatusForbidden, rec.Code)
					require.Equal(t, code, gjson.Get(rec.Body.String(), "error.code").String())
				})
			}
		}
	}
}
