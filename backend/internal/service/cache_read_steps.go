package service

import (
	"encoding/json"
	"errors"
	"math/big"
	"strconv"

	"github.com/tidwall/gjson"
)

// Preserve each upstream turn's context length and price tier while allocating
// the exact customer classification already returned on the wire. Integer
// remainders are assigned cumulatively, so the parts always equal the total.
func redistributeCacheReadSteps(steps []UsageTokens, billed UsageTokens) ([]UsageTokens, error) {
	if len(steps) == 0 {
		return nil, nil
	}
	out := append([]UsageTokens(nil), steps...)
	var total UsageTokens
	for _, step := range steps {
		if err := validateCacheReadBuckets(cacheReadBuckets(step)); err != nil {
			return nil, err
		}
		total.InputTokens += step.InputTokens
		total.CacheReadTokens += step.CacheReadTokens
		total.ImageInputTokens += step.ImageInputTokens
		total.ImageCacheReadTokens += step.ImageCacheReadTokens
		total.AudioInputTokens += step.AudioInputTokens
		total.AudioCacheReadTokens += step.AudioCacheReadTokens
	}
	if total.InputTokens+total.CacheReadTokens != billed.InputTokens+billed.CacheReadTokens ||
		total.ImageInputTokens+total.ImageCacheReadTokens != billed.ImageInputTokens+billed.ImageCacheReadTokens ||
		total.AudioInputTokens+total.AudioCacheReadTokens != billed.AudioInputTokens+billed.AudioCacheReadTokens {
		return nil, errors.New("cache billing turn totals do not match aggregate")
	}
	allocate := func(delta int, kind string) error {
		if delta == 0 {
			return nil
		}
		weights := make([]int, len(out))
		sum := 0
		for i, step := range out {
			if kind == "image" {
				if delta < 0 {
					weights[i] = step.ImageCacheReadTokens
				} else {
					weights[i] = step.ImageInputTokens
				}
			} else if kind == "audio" {
				if delta < 0 {
					weights[i] = step.AudioCacheReadTokens
				} else {
					weights[i] = step.AudioInputTokens
				}
			} else {
				if delta < 0 {
					weights[i] = step.CacheReadTokens - step.ImageCacheReadTokens - step.AudioCacheReadTokens
				} else {
					weights[i] = step.InputTokens - step.ImageInputTokens - step.AudioInputTokens
				}
			}
			if weights[i] < 0 {
				return errors.New("invalid cache billing turn image breakdown")
			}
			sum += weights[i]
		}
		amount := delta
		if amount < 0 {
			amount = -amount
		}
		if amount > sum {
			return errors.New("cache billing turn allocation exceeds capacity")
		}
		previous, cumulative := 0, 0
		for i, weight := range weights {
			cumulative += weight
			n := new(big.Int).Mul(big.NewInt(int64(amount)), big.NewInt(int64(cumulative)))
			next := int(n.Quo(n, big.NewInt(int64(sum))).Int64())
			change := next - previous
			previous = next
			if delta < 0 {
				change = -change
			}
			out[i].CacheReadTokens += change
			out[i].InputTokens -= change
			if kind == "image" {
				out[i].ImageCacheReadTokens += change
				out[i].ImageInputTokens -= change
			} else if kind == "audio" {
				out[i].AudioCacheReadTokens += change
				out[i].AudioInputTokens -= change
			}
		}
		return nil
	}
	imageDelta := billed.ImageCacheReadTokens - total.ImageCacheReadTokens
	if err := allocate(imageDelta, "image"); err != nil {
		return nil, err
	}
	audioDelta := billed.AudioCacheReadTokens - total.AudioCacheReadTokens
	if err := allocate(audioDelta, "audio"); err != nil {
		return nil, err
	}
	if err := allocate(billed.CacheReadTokens-total.CacheReadTokens-imageDelta-audioDelta, "text"); err != nil {
		return nil, err
	}
	for _, step := range out {
		if err := validateCacheReadBuckets(cacheReadBuckets(step)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func withOpenAICacheReadSteps(turns []OpenAIUsage, tokens UsageTokens) ([]OpenAIUsage, error) {
	steps := make([]UsageTokens, len(turns))
	for i := range turns {
		steps[i] = turns[i].billingUsageTokens()
	}
	adjusted, err := redistributeCacheReadSteps(steps, tokens)
	if err != nil {
		return nil, err
	}
	out := append([]OpenAIUsage(nil), turns...)
	for i, step := range adjusted {
		out[i].CacheReadInputTokens = step.CacheReadTokens
		out[i].ImageInputTokens = step.ImageInputTokens + step.ImageCacheReadTokens + step.ImageInputUnclassifiedTokens
		out[i].ImageCacheReadTokens = step.ImageCacheReadTokens
		out[i].AudioCacheReadTokens = step.AudioCacheReadTokens
	}
	return out, nil
}

// A compaction is a separately priced input. Apply the frozen sample to the
// message total and to each compaction, then retain the individual price tiers.
func settleClaudeCacheRead(p *cacheReadDownstreamProjection, account *Account, keyID, userID int64,
	eventID string, original ClaudeUsage, current *ClaudeUsage) (*CacheReadBillingAudit, error) {
	original.useCompactionBillingTop()
	current.useCompactionBillingTop()
	tokens := current.billingUsageTokens()
	audit, err := p.settle(account, keyID, userID, eventID, original.billingUsageTokens(), original, &tokens)
	if err != nil || audit == nil {
		return audit, err
	}
	current.setBillingTokenBuckets(tokens)
	if current.compaction == nil || len(current.compaction.compactions) == 0 {
		return audit, nil
	}
	if original.compaction == nil || len(original.compaction.compactions) != len(current.compaction.compactions) {
		return nil, errors.New("cache billing compaction snapshots do not match")
	}
	beforeTotals := current.compactionBillingTotals()
	beforeTotals.InputTokens += audit.Before.Input - audit.Billed.Input
	beforeTotals.CacheReadTokens += audit.Before.CacheRead - audit.Billed.CacheRead
	adjusted := *current.compaction
	beforeTop := tokens
	beforeTop.InputTokens, beforeTop.CacheReadTokens = audit.Before.Input, audit.Before.CacheRead
	if len(adjusted.messages) > 0 && adjusted.top == beforeTop {
		adjusted.messages, err = redistributeCacheReadSteps(adjusted.messages, tokens)
		if err != nil {
			return nil, err
		}
	} else {
		adjusted.messages = nil
	}
	adjusted.top = tokens
	adjusted.compactions = append([]UsageTokens(nil), adjusted.compactions...)
	for i := range adjusted.compactions {
		_, err = p.settle(account, keyID, userID, eventID, original.compaction.compactions[i],
			original.compaction.compactions[i], &adjusted.compactions[i])
		if err != nil {
			return nil, err
		}
	}
	current.compaction = &adjusted
	audit.Original = cacheReadBuckets(original.compactionBillingTotals())
	audit.Before = cacheReadBuckets(beforeTotals)
	audit.Billed = cacheReadBuckets(current.compactionBillingTotals())
	audit.OriginalUsage, err = json.Marshal(struct {
		Top   ClaudeUsage   `json:"top"`
		Steps []UsageTokens `json:"steps"`
	}{original, original.compactionBillingSteps()})
	return audit, err
}

// Native Anthropic replies use the same partition through the OpenAI gateway.
// The internal bridge records the authoritative message total separately.
func openAICompactionCacheUsage(result *OpenAIForwardResult) (*ClaudeUsage, error) {
	if result.anthropicCompactionTop == nil || len(result.TurnUsages) == 0 {
		return nil, nil
	}
	top := *result.anthropicCompactionTop
	steps := make([]UsageTokens, len(result.TurnUsages))
	for i := range steps {
		steps[i] = result.TurnUsages[i].billingUsageTokens()
	}
	var sum UsageTokens
	boundary := -1
	for i, step := range steps {
		if !addAnthropicIterationTokens(&sum, step) {
			return nil, errors.New("invalid compaction billing total")
		}
		if sum == top {
			boundary = i + 1
			break
		}
	}
	if boundary < 0 {
		return nil, errors.New("compaction message total does not match billing steps")
	}
	usage := &ClaudeUsage{compaction: &anthropicCompactionUsage{top: top, compactions: steps[boundary:]}}
	usage.setBillingTokenBuckets(top)
	if boundary > 1 {
		usage.compaction.messages = steps[:boundary]
	}
	return usage, nil
}

// Iteration counters are public usage too. Reuse the settlement allocation so
// the message parts sum exactly to the adjusted top, including integer rounding.
func rewriteCacheReadIterations(payload []byte, path string, raw gjson.Result, billed CacheReadTokenBuckets, policy CacheReadPolicy, sample float64) ([]byte, error) {
	iterations := raw.Get("iterations")
	if !iterations.IsArray() {
		return payload, nil
	}
	var usage ClaudeUsage
	snapshot, valid := usage.observeCompactionUsage(raw)
	if !valid {
		return nil, errors.New("invalid compaction usage in cache projection")
	}
	if !snapshot || usage.compaction == nil {
		return payload, nil
	}
	var messages []UsageTokens
	var err error
	if len(usage.compaction.messages) > 0 {
		top := usage.compaction.top
		top.InputTokens, top.CacheReadTokens = billed.Input, billed.CacheRead
		messages, err = redistributeCacheReadSteps(usage.compaction.messages, top)
		if err != nil {
			return nil, err
		}
	}
	messageIndex := 0
	for i, entry := range iterations.Array() {
		kind := entry.Get("type").String()
		if kind != "message" && kind != "compaction" {
			continue
		}
		tokens, ok := readAnthropicIterationTokens(entry)
		if !ok {
			return nil, errors.New("invalid iteration usage in cache projection")
		}
		projected := cacheReadBuckets(tokens)
		if kind == "message" && len(messages) > 0 {
			projected = cacheReadBuckets(messages[messageIndex])
			messageIndex++
		} else if kind == "message" && tokens == usage.compaction.top {
			projected = billed
		} else {
			projected, _, err = applyCacheReadSample(policy, projected, projected, sample)
			if err != nil {
				return nil, err
			}
		}
		payload, err = writeCacheReadWireBuckets(payload, path+".iterations."+strconv.Itoa(i), entry, projected, true)
		if err != nil {
			return nil, err
		}
	}
	return payload, nil
}
