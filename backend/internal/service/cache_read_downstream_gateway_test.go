//go:build unit

package service

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestCacheReadDownstreamActualForwardAndSettlement(t *testing.T) {
	for _, route := range []string{"responses", "chat/completions", "messages"} {
		for _, stream := range []bool{false, true} {
			for _, mode := range []string{"cap", "subtract", "multiplier"} {
				t.Run(fmt.Sprintf("%s/%t/%s", route, stream, mode), func(t *testing.T) {
					extra := map[string]any{CacheReadPolicyEnabledKey: true, "cache_read_mode": mode,
						"cache_read_ratio_percent": 70.0, "cache_read_ratio_jitter_percent": 4.0,
						"cache_read_subtract_min_percent": 5, "cache_read_subtract_max_percent": 10,
						"cache_read_multiplier_min": .7, "cache_read_multiplier_max": .9}
					c, recorder, ctx, _ := cacheWireFixture(t, "/v1/"+route, extra)
					account := nativeAnthropicTestAccount()
					account.Extra = map[string]any{}
					for k, v := range extra {
						account.Extra[k] = v
					}
					message := `{"id":"msg_cache_wire","type":"message","role":"assistant","model":"k3","content":[{"type":"text","text":"hello"}],"usage":{"input_tokens":10428,"output_tokens":366,"cache_read_input_tokens":53632,"cache_creation_input_tokens":0}}`
					payload, contentType := message, "application/json"
					if stream || route != "messages" {
						payload = "event: message_start\ndata: {\"type\":\"message_start\",\"message\":" + message + "}\n\n"
						payload = withAnthropicFixtureContent(payload)
						payload += "event: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":366},\"delta\":{\"stop_reason\":\"end_turn\"}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"
						contentType = "text/event-stream"
					}
					upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200,
						Header: http.Header{"Content-Type": []string{contentType}, "X-Request-Id": []string{"cache-wire-upstream"}},
						Body:   io.NopCloser(strings.NewReader(payload))}}
					svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
					body := []byte(fmt.Sprintf(`{"model":"k3","max_tokens":512,"messages":[{"role":"user","content":"hello"}],"stream":%t}`, stream))
					var result *OpenAIForwardResult
					var err error
					switch route {
					case "responses":
						body = []byte(fmt.Sprintf(`{"model":"k3","input":"hello","stream":%t}`, stream))
						result, err = svc.Forward(ctx, c, account, body)
					case "chat/completions":
						result, err = svc.ForwardAsChatCompletions(ctx, c, account, body, "", "")
					case "messages":
						result, err = svc.ForwardAsAnthropic(ctx, c, account, body, "", "")
					}
					require.NoError(t, err)
					require.NotNil(t, result)
					require.NotNil(t, result.cacheReadProjection)
					require.Equal(t, 53632, result.Usage.CacheReadInputTokens, "account cost must retain provider evidence")
					wire := lastCacheWireUsage(t, recorder.Body.String())
					var tokens CacheReadTokenBuckets
					if route == "messages" {
						u := parseClaudeUsageFromResponseBody([]byte(`{"usage":` + wire.Raw + `}`))
						tokens = cacheReadBuckets(u.billingUsageTokens())
					} else {
						u, ok := openAIUsageFromGJSON(wire)
						require.True(t, ok)
						tokens = cacheReadBuckets(u.billingUsageTokens())
					}
					key := getAPIKeyFromContext(c)
					logs, bills := &openAIRecordUsageLogRepoStub{inserted: true}, &openAIRecordUsageBillingRepoStub{}
					billing := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, bills, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
					result.Model = "gpt-6.2-astra"
					require.NoError(t, billing.RecordUsage(ctx, &OpenAIRecordUsageInput{Result: result, Account: account, APIKey: key, User: key.User}))
					require.NotNil(t, logs.lastLog.CacheReadBilling)
					require.Equal(t, logs.lastLog.InputTokens, tokens.Input)
					require.Equal(t, logs.lastLog.CacheReadTokens, tokens.CacheRead)
					require.Equal(t, logs.lastLog.OutputTokens, tokens.Output)
					require.Equal(t, int64(tokens.Input+tokens.CacheRead+tokens.CacheWrite+tokens.Output), wire.Get("total_tokens").Int())
					require.Equal(t, 53632, logs.lastLog.CacheReadBilling.Original.CacheRead)
					require.Equal(t, logs.lastLog.CacheReadTokens, bills.lastCmd.CacheReadTokens)
				})
			}
		}
	}
}

func lastCacheWireUsage(t *testing.T, body string) gjson.Result {
	t.Helper()
	if gjson.Valid(body) {
		for _, p := range []string{"usage", "response.usage", "message.usage"} {
			if u := gjson.Get(body, p); u.IsObject() {
				return u
			}
		}
	}
	var last gjson.Result
	for _, line := range strings.Split(body, "\n") {
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		for _, p := range []string{"usage", "response.usage", "message.usage"} {
			if u := gjson.Get(payload, p); u.IsObject() {
				last = u
			}
		}
	}
	require.True(t, last.IsObject(), "missing downstream usage")
	return last
}
