package service

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpenAIReportedCachedImageUsageKeepsDisjointBuckets(t *testing.T) {
	for _, chat := range []bool{false, true} {
		details := map[string]any{"image_tokens": 90, "cached_tokens": 80,
			"cached_tokens_details": map[string]any{"image_tokens": 70}}
		usage := map[string]any{"input_tokens": 100, "output_tokens": 20, "input_tokens_details": details}
		if chat {
			usage = map[string]any{"prompt_tokens": 100, "completion_tokens": 20, "prompt_tokens_details": details}
		}
		body, err := json.Marshal(map[string]any{"usage": usage})
		require.NoError(t, err)
		parsed, ok := extractOpenAIUsageFromJSONBytes(body)
		require.True(t, ok)
		require.Equal(t, 70, parsed.ImageCacheReadTokens)
		tokens := parsed.billingUsageTokens()
		require.Equal(t, 20, tokens.InputTokens)
		require.Equal(t, 20, tokens.ImageInputTokens)
		require.Equal(t, 70, tokens.ImageCacheReadTokens)
		require.NoError(t, validateCacheReadBuckets(cacheReadBuckets(tokens)))
		original := tokens
		account := &Account{ID: 1, Extra: map[string]any{"cache_read_policy_enabled": true,
			"cache_read_mode": "subtract", "cache_read_subtract_min_percent": 20,
			"cache_read_subtract_max_percent": 20}}
		audit, err := applyCacheReadBilling(account, 2, 3, "fixture-image-cache", original, parsed, &tokens)
		require.NoError(t, err)
		require.NotNil(t, audit)
		require.Equal(t, 100, tokens.InputTokens+tokens.CacheReadTokens)
		require.Equal(t, 90, tokens.ImageInputTokens+tokens.ImageCacheReadTokens)
		require.Equal(t, 100, parsed.InputTokens)
		require.Equal(t, 80, parsed.CacheReadInputTokens)
		require.Equal(t, 70, parsed.ImageCacheReadTokens)
		require.NoError(t, validateCacheReadBuckets(cacheReadBuckets(tokens)))
	}
}

func TestOpenAIUnreportedImageCacheIsNotInferred(t *testing.T) {
	body, err := json.Marshal(map[string]any{"usage": map[string]any{
		"input_tokens": 100, "output_tokens": 20,
		"input_tokens_details": map[string]int{"image_tokens": 90, "cached_tokens": 80},
	}})
	require.NoError(t, err)
	parsed, ok := extractOpenAIUsageFromJSONBytes(body)
	require.True(t, ok)
	require.Zero(t, parsed.ImageCacheReadTokens)
	tokens := parsed.billingUsageTokens()
	require.Equal(t, 90, tokens.ImageInputUnclassifiedTokens)
	require.Zero(t, tokens.ImageInputTokens)
	require.NoError(t, validateCacheReadBuckets(cacheReadBuckets(tokens)))
	require.NoError(t, validateUnclassifiedImagePricing(tokens, &ModelPricing{InputPricePerToken: 1, CacheReadPricePerToken: .1}))
	require.Error(t, validateUnclassifiedImagePricing(tokens, &ModelPricing{InputPricePerToken: 1, ImageInputPricePerToken: 2}))
}
