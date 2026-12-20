//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestCacheReadNativeWireAndSettlement(t *testing.T) {
	for _, platform := range []string{PlatformGemini, PlatformAntigravity} {
		for _, stream := range []bool{false, true} {
			for _, mode := range []string{"cap", "multiplier", "subtract"} {
				for _, exempt := range []bool{false, true} {
					for _, force := range []bool{false, true} {
						t.Run(fmt.Sprintf("%s/%t/%s/exempt=%t/force=%t", platform, stream, mode, exempt, force), func(t *testing.T) {
							extra := map[string]any{CacheReadPolicyEnabledKey: true, "cache_read_mode": mode, "cache_read_ratio_percent": 70, "cache_read_multiplier_min": .75, "cache_read_multiplier_max": .75, "cache_read_subtract_min_percent": 15, "cache_read_subtract_max_percent": 15}
							if exempt {
								extra[CacheReadExemptUserIDsKey] = []int64{458}
							}
							c, recorder, ctx, account := cacheWireFixture(t, "/v1beta/models/gemini-2.5-flash:generateContent", extra)
							account.Platform = platform
							key := getAPIKeyFromContext(c)
							logs, bills := &openAIRecordUsageLogRepoStub{inserted: true}, &openAIRecordUsageBillingRepoStub{}
							svc := newGatewayRecordUsageServiceWithBillingRepoForTest(logs, bills, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{})
							body, err := json.Marshal(map[string]any{"responseId": "native-fixture", "candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"text": "hello"}}}}}, "usageMetadata": map[string]any{"promptTokenCount": 10000, "cachedContentTokenCount": 8000, "candidatesTokenCount": 7, "thoughtsTokenCount": 3, "totalTokenCount": 10010, "cacheTokensDetails": []any{map[string]any{"modality": "TEXT", "tokenCount": 6000}, map[string]any{"modality": "IMAGE", "tokenCount": 2000}}}})
							require.NoError(t, err)
							raw := *extractGeminiUsage(body)
							result, err := svc.ForwardWithCacheReadUsage(ctx, c, account, "gemini-2.5-flash", force, func(forwardCtx context.Context) (*ForwardResult, error) {
								if stream {
									c.Header("Content-Type", "text/event-stream")
									_, err = c.Writer.Write(append(append([]byte("data: "), body...), []byte("\n\n")...))
									c.Writer.Flush()
								} else {
									c.Data(200, "application/json", body)
								}
								return &ForwardResult{RequestID: "native-fixture", Model: "gemini-2.5-flash", Usage: raw, Duration: time.Second}, err
							})
							require.NoError(t, err)
							wire := strings.TrimSpace(strings.TrimPrefix(recorder.Body.String(), "data: "))
							require.Equal(t, int64(10000), gjson.Get(wire, "usageMetadata.promptTokenCount").Int())
							require.Equal(t, int64(7), gjson.Get(wire, "usageMetadata.candidatesTokenCount").Int())
							require.Equal(t, int64(3), gjson.Get(wire, "usageMetadata.thoughtsTokenCount").Int())
							require.Equal(t, int64(10010), gjson.Get(wire, "usageMetadata.totalTokenCount").Int())
							require.Equal(t, "hello", gjson.Get(wire, "candidates.0.content.parts.0.text").String())
							require.Equal(t, raw, result.Usage)
							require.NoError(t, svc.RecordUsage(ctx, &RecordUsageInput{Result: result, Account: account, APIKey: key, User: key.User, ForceCacheBilling: force}))
							if exempt {
								require.Nil(t, logs.lastLog.CacheReadBilling)
								require.JSONEq(t, string(body), wire)
							} else {
								require.EqualValues(t, logs.lastLog.CacheReadTokens, gjson.Get(wire, "usageMetadata.cachedContentTokenCount").Int())
								require.Equal(t, 10000-logs.lastLog.CacheReadTokens, logs.lastLog.InputTokens)
								require.Equal(t, 8000, logs.lastLog.CacheReadBilling.Original.CacheRead)
								require.Equal(t, 10, logs.lastLog.OutputTokens)
								require.Equal(t, logs.lastLog.CacheReadTokens, bills.lastCmd.CacheReadTokens)
								parts := gjson.Get(wire, "usageMetadata.cacheTokensDetails").Array()
								require.EqualValues(t, logs.lastLog.CacheReadTokens, parts[0].Get("tokenCount").Int()+parts[1].Get("tokenCount").Int())
							}
						})
					}
				}
			}
		}
	}
}

func TestCacheReadNativeInvalidCountersFailBeforeBilling(t *testing.T) {
	for _, counters := range []map[string]any{
		{"promptTokenCount": 100, "cachedContentTokenCount": 101},
		{"promptTokenCount": 100, "cachedContentTokenCount": -1},
		{"promptTokenCount": "100", "cachedContentTokenCount": 50},
		{"promptTokenCount": 100, "cachedContentTokenCount": 50.5},
		{"cachedContentTokenCount": 10},
	} {
		c, _, ctx, account := cacheWireFixture(t, "/v1beta/models/test:generateContent", nil)
		_, projection, finish := beginCacheReadUsageProjection(ctx, c, account)
		payload, err := json.Marshal(map[string]any{"usageMetadata": counters})
		require.NoError(t, err)
		_, err = projection.rewrite(payload, false)
		require.Error(t, err)
		require.NoError(t, finish())
	}
}

func TestCacheReadNativeGroundingPreservesTokenClassification(t *testing.T) {
	c, recorder, ctx, account := cacheWireFixture(t, "/v1beta/models/gemini-2.5-flash:generateContent", nil)
	account.Platform = PlatformGemini
	body := []byte("{\"usageMetadata\":{\"promptTokenCount\":10000,\"cachedContentTokenCount\":8000,\"candidatesTokenCount\":10},\"candidates\":[{\"groundingMetadata\":{\"webSearchQueries\":[\"fixture\"]}}]}")
	svc := &GatewayService{}
	_, err := svc.ForwardWithCacheReadUsage(ctx, c, account, "gemini-2.5-flash", false, func(context.Context) (*ForwardResult, error) {
		c.Data(200, "application/json", body)
		return &ForwardResult{Usage: *extractGeminiUsage(body)}, nil
	})
	require.NoError(t, err)
	require.Equal(t, int64(7200), gjson.Get(recorder.Body.String(), "usageMetadata.cachedContentTokenCount").Int())
	require.Equal(t, "fixture", gjson.Get(recorder.Body.String(), "candidates.0.groundingMetadata.webSearchQueries.0").String())
}
