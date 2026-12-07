package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIUnknownImageCacheObservedCounters(t *testing.T) {
	for _, x := range [][3]int{{80481, 77568, 23066}, {79048, 72832, 21578}, {100, 80, 90}} {
		for _, chat := range []bool{false, true} {
			field, details := "input_tokens", "input_tokens_details"
			if chat {
				field, details = "prompt_tokens", "prompt_tokens_details"
			}
			body := []byte(fmt.Sprintf(`{"id":"response_fixture","usage":{%q:%d,"output_tokens":20,%q:{"cached_tokens":%d,"image_tokens":%d}}}`, field, x[0], details, x[1], x[2]))
			u, ok := extractOpenAIUsageFromJSONBytes(body)
			require.True(t, ok)
			original := u
			tokens := u.billingUsageTokens()
			require.Equal(t, x[2], tokens.ImageInputUnclassifiedTokens)
			require.Equal(t, x[0]-x[1], tokens.InputTokens)
			require.Equal(t, x[1], tokens.CacheReadTokens)
			require.Zero(t, tokens.ImageInputTokens)
			require.Zero(t, tokens.ImageCacheReadTokens)
			for _, mode := range []string{"cap", "subtract", "multiplier"} {
				p := cachePolicy(mode)
				policy := map[string]any{CacheReadPolicyEnabledKey: true, "cache_read_mode": mode, "cache_read_ratio_percent": p.Cap, "cache_read_ratio_jitter_percent": p.Jitter, "cache_read_subtract_min_percent": p.SubtractMin, "cache_read_subtract_max_percent": p.SubtractMax, "cache_read_multiplier_min": p.MultiplierMin, "cache_read_multiplier_max": p.MultiplierMax}
				path := "/v1/responses"
				if chat {
					path = "/v1/chat/completions"
				}
				c, rec, ctx, account := cacheWireFixture(t, path, policy)
				_, plan, finish := beginCacheReadUsageProjection(ctx, c, account)
				c.Data(200, "application/json", body)
				require.NoError(t, finish())
				billed := tokens
				audit, err := plan.settle(account, 957, 458, plan.eventID, tokens, u, &billed)
				require.NoError(t, err)
				require.Equal(t, x[0], billed.InputTokens+billed.CacheReadTokens)
				require.Equal(t, x[2], audit.Billed.ImageInputUnclassified)
				require.EqualValues(t, billed.CacheReadTokens, gjson.Get(rec.Body.String(), "usage."+details+".cached_tokens").Int())
				require.EqualValues(t, x[2], gjson.Get(rec.Body.String(), "usage."+details+".image_tokens").Int())
				require.False(t, gjson.Get(rec.Body.String(), "usage."+details+".cached_tokens_details.image_tokens").Exists())
				require.Equal(t, original, u)
				require.EqualValues(t, x[2], gjson.GetBytes(audit.OriginalUsage, "image_input_tokens").Int())
				pricing := &ModelPricing{InputPricePerToken: 2e-6, CacheReadPricePerToken: .2e-6, OutputPricePerToken: 8e-6}
				svc := &BillingService{cfg: &config.Config{}, fallbackPrices: map[string]*ModelPricing{"claude-sonnet-4": pricing}}
				cost, err := svc.CalculateCostUnified(CostInput{Ctx: context.Background(), Model: "claude-sonnet-4", Tokens: billed, RateMultiplier: 1})
				require.NoError(t, err)
				want := float64(billed.InputTokens)*2e-6 + float64(billed.CacheReadTokens)*.2e-6 + 20*8e-6
				require.InDelta(t, want, cost.TotalCost, 1e-12)
			}
		}
	}
}

func TestOpenAIUnknownImageCacheRequiresValidUnknownEvidence(t *testing.T) {
	for _, field := range []string{"cached_tokens_details.image_tokens", "cached_image_tokens"} {
		for _, value := range []string{"0", "null", "\"0\""} {
			body := `{"usage":{"input_tokens":100,"output_tokens":2,"input_tokens_details":{"cached_tokens":80,"image_tokens":90}}}`
			var data map[string]any
			require.NoError(t, json.Unmarshal([]byte(body), &data))
			var raw any
			require.NoError(t, json.Unmarshal([]byte(value), &raw))
			detail := data["usage"].(map[string]any)["input_tokens_details"].(map[string]any)
			if field == "cached_image_tokens" {
				detail[field] = raw
			} else {
				detail["cached_tokens_details"] = map[string]any{"image_tokens": raw}
			}
			b, _ := json.Marshal(data)
			u, _ := extractOpenAIUsageFromJSONBytes(b)
			// Contradictory numeric zero remains raw evidence but cannot prove the split.
			require.True(t, u.ImageCacheReadReported)
			if value == "0" {
				require.Equal(t, 90, u.billingUsageTokens().ImageInputUnclassifiedTokens)
				require.NoError(t, validateCacheReadBuckets(cacheReadBuckets(u.billingUsageTokens())))
			} else {
				require.Zero(t, u.billingUsageTokens().ImageInputUnclassifiedTokens)
				require.Error(t, validateCacheReadBuckets(cacheReadBuckets(u.billingUsageTokens())))
			}
		}
	}
	for _, u := range []OpenAIUsage{{InputTokens: 100, CacheReadInputTokens: 80, ImageInputTokens: 101}, {InputTokens: 100, CacheReadInputTokens: 101, ImageInputTokens: 90}, {InputTokens: 100, CacheReadInputTokens: 80, ImageInputTokens: 90, CacheCreationInputTokens: 1}, {InputTokens: math.MaxInt32 + 1, CacheReadInputTokens: 80, ImageInputTokens: math.MaxInt32}} {
		require.Error(t, validateCacheReadBuckets(cacheReadBuckets(u.billingUsageTokens())))
	}
}

func TestUnknownImageCacheDoesNotGuessIndependentImagePrice(t *testing.T) {
	u := OpenAIUsage{InputTokens: 100, CacheReadInputTokens: 80, ImageInputTokens: 90}
	tokens := u.billingUsageTokens()
	for _, p := range []*ModelPricing{{InputPricePerToken: 1, ImageInputPricePerToken: 2}, {InputPricePerToken: 1, ImageCacheReadPricePerToken: .2}} {
		s := &BillingService{cfg: &config.Config{}, fallbackPrices: map[string]*ModelPricing{"claude-sonnet-4": p}}
		_, err := s.CalculateCost("claude-sonnet-4", tokens, 1)
		require.ErrorContains(t, err, "image cache breakdown unavailable")
		_, err = s.CalculateCostUnified(CostInput{Model: "claude-sonnet-4", Tokens: tokens, RateMultiplier: 1})
		require.ErrorContains(t, err, "image cache breakdown unavailable")
	}
}

func TestExplicitImageCacheWireComponentsStayConsistent(t *testing.T) {
	for _, alias := range []string{"cached_tokens_details", "cached_image_tokens"} {
		c, rec, ctx, account := cacheWireFixture(t, "/v1/responses", map[string]any{CacheReadPolicyEnabledKey: true, "cache_read_mode": "subtract", "cache_read_subtract_min_percent": 20, "cache_read_subtract_max_percent": 20})
		_, _, finish := beginCacheReadUsageProjection(ctx, c, account)
		detail := map[string]any{"image_tokens": 90, "cached_tokens": 80}
		if alias == "cached_tokens_details" {
			detail[alias] = map[string]int{"image_tokens": 70, "text_tokens": 10}
		} else {
			detail[alias] = 70
		}
		body, _ := json.Marshal(map[string]any{"usage": map[string]any{"input_tokens": 100, "output_tokens": 20, "input_tokens_details": detail}})
		c.Data(200, "application/json", body)
		require.NoError(t, finish())
		u, ok := extractOpenAIUsageFromJSONBytes(rec.Body.Bytes())
		require.True(t, ok)
		require.Equal(t, 60, u.CacheReadInputTokens)
		require.Equal(t, 60, u.ImageCacheReadTokens)
		require.NoError(t, validateCacheReadBuckets(cacheReadBuckets(u.billingUsageTokens())))
		if alias == "cached_tokens_details" {
			require.Zero(t, gjson.Get(rec.Body.String(), "usage.input_tokens_details.cached_tokens_details.text_tokens").Int())
		}
	}
}
