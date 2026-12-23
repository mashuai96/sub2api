package service

import "fmt"

// Keep usage projection independent of the quota-observation and forwarding
// implementations, including historical comparison fixtures.
func (usage OpenAIUsage) billingUsageTokens() UsageTokens {
	creationTokens := usage.CacheCreationInputTokens
	if creationTokens <= 0 {
		creationTokens = max(usage.CacheCreation5mTokens, 0) + max(usage.CacheCreation1hTokens, 0)
	}
	imageCache := min(max(usage.ImageCacheReadTokens, 0), max(usage.CacheReadInputTokens, 0))
	audioCache := min(max(usage.AudioCacheReadTokens, 0), max(usage.CacheReadInputTokens-imageCache, 0))
	if usage.audioInputTokensPresent {
		audioCache = min(audioCache, max(usage.AudioInputTokens, 0))
	}
	netInput := max(usage.InputTokens-usage.CacheReadInputTokens-creationTokens, 0)
	netAudio := 0
	if usage.audioCacheReadTokensPresent && creationTokens == 0 && max(usage.AudioCacheReadTokens, 0) <= max(usage.CacheReadInputTokens-imageCache, 0) && (!usage.audioInputTokensPresent || usage.AudioCacheReadTokens <= usage.AudioInputTokens) {
		imageInput := min(max(usage.ImageInputTokens-usage.ImageCacheReadTokens, 0), netInput)
		netAudio = min(max(usage.AudioInputTokens-audioCache, 0), max(netInput-imageInput, 0))
	}
	tokens := UsageTokens{
		AudioInputTokens:       netAudio,
		AudioCacheReadTokens:   audioCache,
		AudioOutputTokens:      min(max(usage.AudioOutputTokens, 0), max(usage.OutputTokens-min(max(usage.ImageOutputTokens, 0), max(usage.OutputTokens, 0)), 0)),
		InputTokens:            max(usage.InputTokens-usage.CacheReadInputTokens-creationTokens, 0),
		ImageInputTokens:       max(usage.ImageInputTokens-usage.ImageCacheReadTokens, 0),
		ImageCacheReadTokens:   usage.ImageCacheReadTokens,
		OutputTokens:           usage.OutputTokens,
		CacheCreationTokens:    creationTokens,
		CacheCreation5mTokens:  usage.CacheCreation5mTokens,
		CacheCreation1hTokens:  usage.CacheCreation1hTokens,
		CacheCreation30mTokens: usage.CacheCreation30mInputTokens,
		CacheCreation12hTokens: usage.CacheCreation12hInputTokens,
		CacheReadTokens:        usage.CacheReadInputTokens,
		ImageOutputTokens:      usage.ImageOutputTokens,
	}
	// image_tokens is a total, not necessarily the non-cached image subset.
	// Missing or contradictory zero detail leaves the intersection unknown.
	// Keep it explicit rather than inventing cached images
	// or rejecting sound aggregate counters used by ordinary vision/chat models.
	if !usage.imageCacheReadInvalid && usage.ImageCacheReadTokens == 0 &&
		usage.CacheReadInputTokens > 0 && creationTokens == 0 &&
		usage.InputTokens >= usage.CacheReadInputTokens && usage.ImageInputTokens <= usage.InputTokens &&
		usage.ImageInputTokens > tokens.InputTokens {
		tokens.ImageInputUnclassifiedTokens = usage.ImageInputTokens
		tokens.ImageInputTokens = 0
	}
	return tokens
}

func validateUnclassifiedImagePricing(tokens UsageTokens, pricing *ModelPricing) error {
	if tokens.ImageInputUnclassifiedTokens <= 0 {
		return nil
	}
	// Independently priced image inputs need the actual cached intersection.
	// Do not guess a split, silently charge a lower tier, or count input twice.
	if pricing == nil || pricing.operatorRule != nil || pricing.ImageInputPricePerToken != 0 || pricing.ImageCacheReadPricePerToken != 0 {
		return fmt.Errorf("image cache breakdown unavailable for independent image pricing")
	}
	return validateCacheReadBuckets(cacheReadBuckets(tokens))
}

func (s *BillingService) calculateCostWithServiceTierPolicy(
	model string,
	tokens UsageTokens,
	rateMultiplier float64,
	serviceTier string,
	longContextBillingEnabled bool,
) (*CostBreakdown, error) {
	return s.calculateCostInternalWithPolicy(model, tokens, rateMultiplier, serviceTier, nil, longContextBillingEnabled)
}
