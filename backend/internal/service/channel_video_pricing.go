package service

import (
	"errors"
	"strings"
)

func CloneVideoPriceRules(rules []VideoPriceRule) []VideoPriceRule {
	if rules == nil {
		return nil
	}
	out := append([]VideoPriceRule{}, rules...)
	for i := range out {
		if v := out[i].GenerateAudio; v != nil {
			n := *v
			out[i].GenerateAudio = &n
		}
		if v := out[i].HasReferenceVideo; v != nil {
			n := *v
			out[i].HasReferenceVideo = &n
		}
		if v := out[i].PriceMultiplier; v != nil {
			n := *v
			out[i].PriceMultiplier = &n
		}
	}
	return out
}

// Video rules price the submitted model, not a mapped provider alias. Exact
// model lists keep catalogue disclosure and asynchronous billing identical.
func ValidateChannelVideoPricing(p ChannelModelPricing) error {
	if len(p.VideoPriceRules) == 0 {
		return nil
	}
	if p.BillingMode != BillingModeVideo {
		return errors.New("video price rules require video billing mode")
	}
	if len(p.Models) == 0 {
		return errors.New("video price rules require at least one model")
	}
	if p.TimePricing != nil || p.PerRequestPrice != nil || len(p.Intervals) > 0 || len(p.ReasoningEffortMultipliers) > 0 {
		return errors.New("video price rules cannot be combined with legacy tiers, time or reasoning multipliers")
	}
	if err := ValidateVideoPriceRules(p.VideoPriceRules); err != nil {
		return err
	}
	models := make(map[string]bool, len(p.Models))
	for _, model := range p.Models {
		if strings.TrimSpace(model) == "" || strings.Contains(model, "*") {
			return errors.New("video price rules require explicit model names")
		}
		models[strings.ToLower(model)] = true
	}
	for _, rule := range p.VideoPriceRules {
		if rule.Model != "" && rule.Model != "*" && !models[strings.ToLower(rule.Model)] {
			return errors.New("video rule model is not in the pricing entry")
		}
	}
	for _, model := range p.Models {
		if len(ChannelVideoRulesForModel(&p, model)) == 0 {
			return errors.New("each video model requires at least one price rule")
		}
	}
	return nil
}

func ChannelVideoRulesForModel(p *ChannelModelPricing, model string) []VideoPriceRule {
	if p == nil || p.BillingMode != BillingModeVideo {
		return nil
	}
	var rules []VideoPriceRule
	for _, rule := range p.VideoPriceRules {
		if rule.Model == "" || rule.Model == "*" || strings.EqualFold(rule.Model, model) {
			rule.Model = model
			rules = append(rules, rule)
		}
	}
	return CloneVideoPriceRules(rules)
}

// A configured channel owns this model's entire price card. An unmatched
// resolution must fail closed, never fall through to a stale group default.
func ApplyChannelVideoPricing(base *VideoGroupPricing, p *ChannelModelPricing, model string) *VideoGroupPricing {
	if p == nil || len(p.VideoPriceRules) == 0 {
		return base
	}
	out := &VideoGroupPricing{Mode: VideoPricingPerSecond, Strict: true, Rules: ChannelVideoRulesForModel(p, model)}
	if base != nil {
		out.RateIndependent, out.RateMultiplier = base.RateIndependent, base.RateMultiplier
		out.MaxInflightPerUser = base.MaxInflightPerUser
	}
	return out
}
