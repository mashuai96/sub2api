package service

import (
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"testing"
)

func TestMS92CacheReadAudioWireAndSettlement(t *testing.T) {
	for _, path := range []string{"/v1/responses", "/v1/chat/completions"} {
		t.Run(path, func(t *testing.T) {
			c, rec, ctx, account := cacheWireFixture(t, path, map[string]any{CacheReadPolicyEnabledKey: true, "cache_read_mode": "cap", "cache_read_ratio_percent": 10})
			_, plan, finish := beginCacheReadUsageProjection(ctx, c, account)
			usage := `{"input_tokens":1000,"output_tokens":20,"input_tokens_details":{"cached_tokens":800,"image_tokens":300,"audio_tokens":400,"cached_tokens_details":{"image_tokens":250,"audio_tokens":350,"text_tokens":200}},"output_tokens_details":{"audio_tokens":10}}`
			raw, ok := openAIUsageFromGJSON(gjson.Parse(usage))
			require.True(t, ok)
			original := raw.billingUsageTokens()
			require.Equal(t, 50, original.AudioInputTokens)
			require.Equal(t, 350, original.AudioCacheReadTokens)
			c.Data(200, "application/json", []byte(`{"id":"ms92-audio","usage":`+usage+"}"))
			require.NoError(t, finish())
			wire, ok := openAIUsageFromGJSON(gjson.Get(rec.Body.String(), "usage"))
			require.True(t, ok)
			tokens := original
			audit, err := plan.settle(account, 957, 458, plan.eventID, original, raw, &tokens)
			require.NoError(t, err)
			require.Equal(t, 900, tokens.InputTokens)
			require.Equal(t, 100, tokens.CacheReadTokens)
			require.Equal(t, 200, tokens.ImageInputTokens)
			require.Equal(t, 100, tokens.ImageCacheReadTokens)
			require.Equal(t, 400, tokens.AudioInputTokens)
			require.Zero(t, tokens.AudioCacheReadTokens)
			require.Equal(t, tokens, wire.billingUsageTokens())
			require.Equal(t, int64(0), gjson.Get(rec.Body.String(), "usage.input_tokens_details.cached_tokens_details.text_tokens").Int())
			require.Equal(t, 350, audit.Original.AudioCacheRead)
			require.Equal(t, 50, audit.Original.AudioInput)
			require.Equal(t, 400, audit.Billed.AudioInput)
			require.Zero(t, audit.Billed.AudioCacheRead)
			turns, err := withOpenAICacheReadSteps([]OpenAIUsage{raw}, tokens)
			require.NoError(t, err)
			require.Equal(t, tokens, turns[0].billingUsageTokens())
		})
	}
}

func TestMS92CacheReadNativeAudioWireAndSettlement(t *testing.T) {
	c, _, ctx, account := cacheWireFixture(t, "/v1beta/models/gemini:generateContent", map[string]any{CacheReadPolicyEnabledKey: true, "cache_read_mode": "cap", "cache_read_ratio_percent": 10})
	p := newCacheReadDownstreamProjection(ctx, c, account)
	raw := []byte(`{"usageMetadata":{"promptTokenCount":1000,"cachedContentTokenCount":800,"candidatesTokenCount":20,"totalTokenCount":1020,"promptTokensDetails":[{"modality":"IMAGE","tokenCount":300},{"modality":"AUDIO","tokenCount":400},{"modality":"TEXT","tokenCount":300}],"cacheTokensDetails":[{"modality":"TEXT","tokenCount":200},{"modality":"IMAGE","tokenCount":250},{"modality":"AUDIO","tokenCount":350}],"candidatesTokensDetails":[{"modality":"AUDIO","tokenCount":10}]}}`)
	updated, err := p.rewriteGeminiUsage(raw, "usageMetadata", gjson.GetBytes(raw, "usageMetadata"))
	require.NoError(t, err)
	original := *extractGeminiUsage(raw)
	current := original
	audit, err := settleClaudeCacheRead(p, account, 957, 458, p.eventID, original, &current)
	require.NoError(t, err)
	require.Equal(t, current.billingUsageTokens(), extractGeminiUsage(updated).billingUsageTokens())
	require.Equal(t, 800, audit.Original.CacheRead)
	require.Equal(t, 100, audit.Billed.CacheRead)
	require.Equal(t, 400, current.AudioInputTokens)
	require.Zero(t, current.AudioCacheReadTokens)
	require.Equal(t, 350, original.AudioCacheReadTokens)
}

func TestMS92CacheReadMixedMediaStepTotals(t *testing.T) {
	steps := []UsageTokens{{InputTokens: 100, CacheReadTokens: 400, ImageInputTokens: 25, ImageCacheReadTokens: 125, AudioInputTokens: 25, AudioCacheReadTokens: 175}, {InputTokens: 100, CacheReadTokens: 400, ImageInputTokens: 25, ImageCacheReadTokens: 125, AudioInputTokens: 25, AudioCacheReadTokens: 175}}
	billed := UsageTokens{InputTokens: 900, CacheReadTokens: 100, ImageInputTokens: 200, ImageCacheReadTokens: 100, AudioInputTokens: 400}
	adjusted, err := redistributeCacheReadSteps(steps, billed)
	require.NoError(t, err)
	var sum UsageTokens
	for i, a := range adjusted {
		require.Equal(t, 500, a.InputTokens+a.CacheReadTokens)
		require.Equal(t, 150, a.ImageInputTokens+a.ImageCacheReadTokens)
		require.Equal(t, 200, a.AudioInputTokens+a.AudioCacheReadTokens)
		require.Equal(t, 175, steps[i].AudioCacheReadTokens)
		sum.InputTokens += a.InputTokens
		sum.CacheReadTokens += a.CacheReadTokens
		sum.ImageInputTokens += a.ImageInputTokens
		sum.ImageCacheReadTokens += a.ImageCacheReadTokens
		sum.AudioInputTokens += a.AudioInputTokens
		sum.AudioCacheReadTokens += a.AudioCacheReadTokens
	}
	require.Equal(t, billed, sum)
}
