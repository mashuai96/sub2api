package service

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Native adapters settle through GatewayService without calling its Forward
// methods. Freeze one projection around their selected-account attempt.
func (s *GatewayService) ForwardWithCacheReadUsage(ctx context.Context, c *gin.Context, account *Account, model string, forceCache bool, forward func(context.Context) (*ForwardResult, error)) (result *ForwardResult, err error) {
	ctx, projection, finish := beginCacheReadUsageProjection(ctx, c, account)
	billingCtx := ctx
	if forceCache {
		billingCtx = WithForceCacheBilling(billingCtx)
	}
	configureClaudeCacheReadProjection(projection, billingCtx, c, account)
	if projection != nil && projection.policy.Enabled && s != nil {
		pricing := s.resolveChannelPricing(ctx, model, getAPIKeyFromContext(c))
		configureCacheReadBillingMode(projection, pricing)
		allowImages := pricing != nil && pricing.Mode == BillingModeToken
		if pricing == nil && isGeminiImageOutputModel(model) {
			projection.policy.Enabled = false
		}
		excluded := false
		projection.eligible = func(payload []byte) bool {
			excluded = excluded || !cacheReadNativeResponseEligible(payload, allowImages)
			return !excluded
		}
	}
	defer func() {
		projectionErr := finish()
		if result != nil && projection != nil {
			result.cacheReadProjection = projection
		}
		if err == nil {
			err = projectionErr
		}
	}()
	return forward(ctx)
}

// Called with the projection mutex held. Gemini prompt counts include cache.
// Preserve prompt/output/thought/total counters and reclassify only cache.
func (p *cacheReadDownstreamProjection) rewriteGeminiUsage(payload []byte, path string, usage gjson.Result) ([]byte, error) {
	count := func(name string) (int, error) {
		v := usage.Get(name)
		if !v.Exists() || v.Type == gjson.Null {
			return 0, nil
		}
		if v.Type != gjson.Number || v.Num < 0 || v.Num > math.MaxInt32 || v.Num != math.Trunc(v.Num) {
			return 0, errors.New("invalid native cache usage count")
		}
		return int(v.Int()), nil
	}
	prompt, err := count("promptTokenCount")
	if err != nil {
		return nil, err
	}
	cached, err := count("cachedContentTokenCount")
	if err != nil {
		return nil, err
	}
	if cached > prompt {
		return nil, errors.New("native cached input exceeds reported prompt total")
	}
	if !usage.Get("promptTokenCount").Exists() {
		return payload, nil
	}
	candidates, err := count("candidatesTokenCount")
	if err != nil {
		return nil, err
	}
	thoughts, err := count("thoughtsTokenCount")
	if err != nil {
		return nil, err
	}
	if candidates > math.MaxInt32-thoughts {
		return nil, errors.New("native output count exceeds billing range")
	}
	original := CacheReadTokenBuckets{Input: prompt - cached, CacheRead: cached, Output: candidates + thoughts}
	if parsed := extractGeminiUsage([]byte(`{"usageMetadata":` + usage.Raw + `}`)); parsed != nil {
		original = cacheReadBuckets(parsed.billingUsageTokens())
	}
	before := original
	if p.beforeBilling != nil {
		before = p.beforeBilling(original)
	}
	p.identity(gjson.GetBytes(payload, "responseId").String())
	billed, _, err := applyCacheReadSample(p.policy, original, before, p.sample)
	if err != nil {
		return nil, err
	}
	if billed.CacheRead == cached {
		return payload, nil
	}
	updated, err := sjson.SetBytes(payload, path+".cachedContentTokenCount", billed.CacheRead)
	if err != nil {
		return nil, err
	}
	// Details may be partial; preserve names and unrelated fields, and retain
	// their proportional part of the new cached classification.
	var cumulative int64
	remaining := map[string]int{"IMAGE": billed.ImageCacheRead, "AUDIO": billed.AudioCacheRead, "TEXT": billed.CacheRead - billed.ImageCacheRead - billed.AudioCacheRead}
	for i, item := range usage.Get("cacheTokensDetails").Array() {
		n := item.Get("tokenCount")
		if n.Type != gjson.Number || n.Num < 0 || n.Num > math.MaxInt32 || n.Num != math.Trunc(n.Num) {
			return nil, errors.New("invalid native cache modality count")
		}
		cumulative += n.Int()
		if cumulative > int64(cached) {
			return nil, errors.New("native cache modality count exceeds cached total")
		}
		modality := strings.ToUpper(item.Get("modality").String())
		budget, known := remaining[modality]
		if !known {
			modality = "TEXT"
			budget = remaining[modality]
		}
		kept := min(int(n.Int()), max(0, budget))
		remaining[modality] -= kept
		updated, err = sjson.SetBytes(updated, path+".cacheTokensDetails."+strconv.Itoa(i)+".tokenCount", kept)
		if err != nil {
			return nil, err
		}
	}
	return updated, nil
}

func cacheReadNativeUsagePath(payload []byte) (string, gjson.Result) {
	for _, path := range []string{"usageMetadata", "response.usageMetadata"} {
		if usage := gjson.GetBytes(payload, path); usage.IsObject() {
			return path, usage
		}
	}
	return "", gjson.Result{}
}

func cacheReadNativeResponseEligible(payload []byte, allowImages bool) bool {
	if countGrokNativeSearchCallsFromJSONBytes(payload) > 0 || gjson.GetBytes(payload, "usage.server_tool_use.web_search_requests").Int() > 0 {
		return false
	}
	if !allowImages && countOpenAIResponseImageOutputsFromJSONBytes(payload) > 0 {
		return false
	}
	for _, prefix := range []string{"candidates", "response.candidates"} {
		for _, candidate := range gjson.GetBytes(payload, prefix).Array() {
			if !allowImages {
				for _, part := range candidate.Get("content.parts").Array() {
					if strings.HasPrefix(part.Get("inlineData.mimeType").String(), "image/") {
						return false
					}
				}
			}
		}
	}
	return true
}
