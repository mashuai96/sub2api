package service

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func cacheWireFixture(t *testing.T, path string, extra map[string]any) (*gin.Context, *httptest.ResponseRecorder, context.Context, *Account) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	ctx := context.WithValue(context.Background(), ctxkey.RequestID, "f03c12ac-2eab-4c9a-b4cc-454129261452")
	c.Request = httptest.NewRequest("POST", path, nil).WithContext(ctx)
	c.Set("api_key", &APIKey{ID: 957, User: &User{ID: 458}})
	if extra == nil {
		extra = map[string]any{CacheReadPolicyEnabledKey: true, "cache_read_mode": "subtract",
			"cache_read_subtract_min_percent": 8, "cache_read_subtract_max_percent": 8}
	}
	return c, w, ctx, &Account{ID: 1375, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Extra: extra}
}

func TestCacheReadDownstreamExactBillAndRawEvidence(t *testing.T) {
	for _, path := range []string{"/v1/responses", "/v1/chat/completions", "/v1/messages"} {
		t.Run(path, func(t *testing.T) {
			c, recorder, ctx, account := cacheWireFixture(t, path, nil)
			_, plan, finish := beginCacheReadUsageProjection(ctx, c, account)
			payload := `{"id":"resp_x","usage":{"input_tokens":64060,"output_tokens":366,"total_tokens":999999,"input_tokens_details":{"cached_tokens":53632}},"output":[{"encrypted_content":"do-not-touch"}]}`
			if strings.Contains(path, "/chat/") {
				payload = `{"id":"chat_x","usage":{"prompt_tokens":64060,"completion_tokens":366,"total_tokens":999999,"prompt_tokens_details":{"cached_tokens":53632}},"choices":[]}`
			}
			if strings.Contains(path, "/messages") {
				payload = `{"id":"msg_x","usage":{"input_tokens":10428,"output_tokens":366,"cache_read_input_tokens":53632,"cache_creation_input_tokens":0},"content":[]}`
			}
			c.Data(200, "application/json", []byte(payload))
			require.NoError(t, finish())
			wire := recorder.Body.String()
			require.Equal(t, int64(64426), gjson.Get(wire, "usage.total_tokens").Int())
			if strings.Contains(path, "/messages") {
				require.Equal(t, int64(15553), gjson.Get(wire, "usage.input_tokens").Int())
				require.Equal(t, int64(48507), gjson.Get(wire, "usage.cache_read_input_tokens").Int())
			} else {
				field, details := "input_tokens", "input_tokens_details"
				if strings.Contains(path, "/chat/") {
					field, details = "prompt_tokens", "prompt_tokens_details"
				}
				require.Equal(t, int64(64060), gjson.Get(wire, "usage."+field).Int())
				require.Equal(t, int64(48507), gjson.Get(wire, "usage."+details+".cached_tokens").Int())
			}
			original := UsageTokens{InputTokens: 10428, CacheReadTokens: 53632, OutputTokens: 366}
			tokens := original
			audit, err := plan.settle(account, 957, 458, plan.eventID, original, original, &tokens)
			require.NoError(t, err)
			require.Equal(t, 15553, tokens.InputTokens)
			require.Equal(t, 48507, tokens.CacheReadTokens)
			require.Equal(t, 53632, audit.Original.CacheRead)
			require.Equal(t, 10428, original.InputTokens)
			require.Equal(t, 8.0, audit.SelectedValue)
			if strings.Contains(path, "/responses") {
				require.Equal(t, "do-not-touch", gjson.Get(wire, "output.0.encrypted_content").String())
			}
		})
	}
}

func TestCacheReadDownstreamSSEChunkBoundariesAndNoDoubleReduction(t *testing.T) {
	c, recorder, ctx, account := cacheWireFixture(t, "/v1/responses", nil)
	_, plan, finish := beginCacheReadUsageProjection(ctx, c, account)
	c.Header("Content-Type", "text/event-stream")
	text := "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\"}\n\n"
	_, err := c.Writer.WriteString(text)
	require.NoError(t, err)
	c.Writer.Flush()
	require.Equal(t, text, recorder.Body.String(), "visible text cannot wait for terminal usage")
	terminal := "event: response.completed\r\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_a\",\"usage\":{\"input_tokens\":64060,\"output_tokens\":366,\"input_tokens_details\":{\"cached_tokens\":53632}}}}\r\n\r\ndata: [DONE]\n\n"
	for i := 0; i < len(terminal); i += 7 {
		_, err = c.Writer.Write([]byte(terminal[i:min(i+7, len(terminal))]))
		require.NoError(t, err)
	}
	require.NoError(t, finish())
	require.Contains(t, recorder.Body.String(), `"cached_tokens":48507`)
	require.Contains(t, recorder.Body.String(), `"total_tokens":64426`)
	require.True(t, strings.HasSuffix(recorder.Body.String(), "data: [DONE]\n\n"))
	for i := 0; i < 2; i++ {
		tokens := UsageTokens{InputTokens: 10428, CacheReadTokens: 53632, OutputTokens: 366}
		_, err := plan.settle(account, 957, 458, plan.eventID, tokens, tokens, &tokens)
		require.NoError(t, err)
		require.Equal(t, 48507, tokens.CacheReadTokens)
	}
}

func TestCacheReadDownstreamAnthropicDelta(t *testing.T) {
	c, recorder, ctx, account := cacheWireFixture(t, "/v1/messages", nil)
	_, plan, finish := beginCacheReadUsageProjection(ctx, c, account)
	c.Header("Content-Type", "text/event-stream")
	for _, event := range []string{
		`{"type":"message_start","message":{"id":"msg_a","usage":{"input_tokens":10428,"cache_read_input_tokens":53632,"output_tokens":0}}}`,
		`{"type":"content_block_delta","delta":{"type":"text_delta","text":"hello"}}`,
		`{"type":"message_delta","usage":{"output_tokens":366}}`,
	} {
		_, err := c.Writer.WriteString("data: " + event + "\n\n")
		require.NoError(t, err)
	}
	require.NoError(t, finish())
	require.Equal(t, 366, plan.last.Output)
	require.Contains(t, recorder.Body.String(), `"total_tokens":64426`)
	tokens := UsageTokens{InputTokens: 10428, CacheReadTokens: 53632, OutputTokens: 366}
	_, err := plan.settle(account, 957, 458, plan.eventID, tokens, tokens, &tokens)
	require.NoError(t, err)
}

func TestCacheReadDownstreamDisabledAndExemptByteExact(t *testing.T) {
	for _, extra := range []map[string]any{
		{CacheReadPolicyEnabledKey: false},
		{CacheReadPolicyEnabledKey: true, CacheReadExemptUserIDsKey: []int64{458}},
	} {
		c, recorder, ctx, account := cacheWireFixture(t, "/v1/responses", extra)
		_, plan, finish := beginCacheReadUsageProjection(ctx, c, account)
		require.NotNil(t, plan)
		require.False(t, plan.policy.Enabled)
		body := `{"usage":{"input_tokens":12,"input_tokens_details":{"cached_tokens":10}}}`
		c.Data(200, "application/json", []byte(body))
		require.NoError(t, finish())
		require.Equal(t, body, recorder.Body.String())
	}
}

func TestCacheReadDownstreamPolicySnapshot(t *testing.T) {
	c, _, ctx, account := cacheWireFixture(t, "/v1/responses", nil)
	_, plan, finish := beginCacheReadUsageProjection(ctx, c, account)
	account.Extra["cache_read_subtract_min_percent"] = 90
	account.Extra["cache_read_subtract_max_percent"] = 90
	c.Data(200, "application/json", []byte(`{"usage":{"input_tokens":64060,"output_tokens":366,"input_tokens_details":{"cached_tokens":53632}}}`))
	require.NoError(t, finish())
	tokens := UsageTokens{InputTokens: 10428, CacheReadTokens: 53632, OutputTokens: 366}
	audit, err := plan.settle(account, 957, 458, plan.eventID, tokens, tokens, &tokens)
	require.NoError(t, err)
	require.Equal(t, 8.0, audit.SelectedValue)
}
