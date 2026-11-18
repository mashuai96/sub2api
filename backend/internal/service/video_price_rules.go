package service

import (
	"encoding/json"
	"errors"
	"math"
)

// Materialize model-specific fallback prices now, so a deployment or pricing
// refresh cannot change the cost of a job that has already been accepted.
func (s *BillingService) freezeVideoPricing(model string, pricing *VideoGroupPricing) (*VideoGroupPricing, error) {
	if pricing == nil {
		pricing = &VideoGroupPricing{Mode: VideoPricingPerSecond, MaxInflightPerUser: defaultVideoMaxInflightPerUser}
	}
	if err := ValidateVideoGroupPricing(pricing); err != nil {
		return nil, err
	}
	b, err := json.Marshal(pricing)
	if err != nil {
		return nil, err
	}
	var frozen VideoGroupPricing
	if err := json.Unmarshal(b, &frozen); err != nil {
		return nil, err
	}
	if pricing.Strict {
		return &frozen, ValidateVideoGroupPricing(&frozen)
	}
	for _, tier := range []struct {
		resolution      string
		second, request **float64
	}{
		{VideoBillingResolution480P, &frozen.Price480P, &frozen.PerRequestPrice480P},
		{VideoBillingResolution720P, &frozen.Price720P, &frozen.PerRequestPrice720P},
		{VideoBillingResolution1080P, &frozen.Price1080P, &frozen.PerRequestPrice1080P},
	} {
		second, request := s.videoPerSecondUnitPrice(model, tier.resolution, pricing), s.videoPerRequestUnitPrice(model, tier.resolution, pricing)
		*tier.second, *tier.request = &second, &request
	}
	return &frozen, ValidateVideoGroupPricing(&frozen)
}

func validVideoMoney(v float64) bool { return v >= 0 && !math.IsNaN(v) && !math.IsInf(v, 0) }

func ValidateVideoGroupPricing(p *VideoGroupPricing) error {
	if p == nil {
		return nil
	}
	if p.Mode != "" && p.Mode != VideoPricingPerSecond && p.Mode != VideoPricingPerRequest {
		return errors.New("invalid video pricing mode")
	}
	if p.MaxInflightPerUser < 0 || !validVideoMoney(p.RateMultiplier) {
		return errors.New("invalid video rate or concurrency limit")
	}
	for _, v := range []*float64{p.Price480P, p.Price720P, p.Price1080P, p.PerRequestPrice480P, p.PerRequestPrice720P, p.PerRequestPrice1080P} {
		if v != nil && !validVideoMoney(*v) {
			return errors.New("video prices must be finite and non-negative")
		}
	}
	for _, tiers := range p.ModelPrices {
		for _, v := range tiers {
			if !validVideoMoney(v) {
				return errors.New("invalid video model price")
			}
		}
	}
	return ValidateVideoPriceRules(p.Rules)
}

// Rules are evaluated in order; empty model/quality/resolution matches any.
// A zero max_duration means no upper bound. unit_price is USD/s or USD/request.
type VideoPriceRule struct {
	Model             string           `json:"model,omitempty"`
	Quality           string           `json:"quality,omitempty"`
	Resolution        string           `json:"resolution,omitempty"`
	MinDuration       int              `json:"min_duration,omitempty"`
	MaxDuration       int              `json:"max_duration,omitempty"`
	Mode              VideoPricingMode `json:"mode"`
	UnitPrice         float64          `json:"unit_price"`
	InputMode         string           `json:"input_mode,omitempty"`
	GenerateAudio     *bool            `json:"generate_audio,omitempty"`
	HasReferenceVideo *bool            `json:"has_reference_video,omitempty"`
	PriceMultiplier   *float64         `json:"price_multiplier,omitempty"`
}

// An omitted/null JSON price is not an explicit free rule. Keep the numeric
// representation for existing persisted snapshots and programmatic rules.
func (r *VideoPriceRule) UnmarshalJSON(data []byte) error {
	type wireRule VideoPriceRule
	var decoded struct {
		wireRule
		UnitPrice *float64 `json:"unit_price"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	if decoded.UnitPrice == nil {
		return errors.New("video rule unit_price must be an explicit number; use 0 for free")
	}
	*r = VideoPriceRule(decoded.wireRule)
	r.UnitPrice = *decoded.UnitPrice
	return nil
}

func ValidateVideoPriceRules(rules []VideoPriceRule) error {
	if len(rules) > 100 {
		return errors.New("at most 100 video price rules are allowed")
	}
	for _, r := range rules {
		if r.PriceMultiplier != nil && !validVideoMoney(*r.PriceMultiplier) {
			return errors.New("invalid video price multiplier")
		}
		switch r.InputMode {
		case "", "text", "image", "first_last_frame", "reference", "reference_video":
		default:
			return errors.New("invalid video pricing input mode")
		}
		if r.UnitPrice < 0 || math.IsNaN(r.UnitPrice) || math.IsInf(r.UnitPrice, 0) || r.MinDuration < 0 || r.MaxDuration < 0 || (r.MaxDuration > 0 && r.MaxDuration < r.MinDuration) {
			return errors.New("invalid video price rule price or duration range")
		}
		if r.Mode != VideoPricingPerSecond && r.Mode != VideoPricingPerRequest {
			return errors.New("video rule mode must be per_second or per_request")
		}
		if r.Resolution != "" {
			if _, ok := LookupVideoBillingResolution(r.Resolution); !ok {
				return errors.New("unsupported video rule resolution")
			}
		}
	}
	return nil
}

func (s *BillingService) CalculateVideoTaskCost(mode VideoPricingMode, model, resolution, quality string, seconds int, pricing *VideoGroupPricing, rate float64) (*CostBreakdown, VideoPricingMode) {
	return s.CalculateVideoRequestCost(mode, VideoRequest{Model: model, Resolution: resolution, Quality: quality, DurationSec: seconds}, pricing, rate)
}

func (s *BillingService) CalculateVideoRequestCost(mode VideoPricingMode, req VideoRequest, pricing *VideoGroupPricing, rate float64) (*CostBreakdown, VideoPricingMode) {
	if pricing != nil {
		for _, r := range pricing.Rules {
			if !videoRuleMatches(r, req) {
				continue
			}
			total := r.UnitPrice
			if r.Mode == VideoPricingPerSecond {
				total *= float64(req.DurationSec)
			}
			if r.PriceMultiplier != nil {
				total *= *r.PriceMultiplier
			}
			return &CostBreakdown{TotalCost: total, ActualCost: total * rate, BillingMode: string(BillingModeVideo)}, r.Mode
		}
	}
	return s.CalculateVideoCostByMode(mode, req.Model, req.Resolution, 1, req.DurationSec, pricing, rate), mode
}

func (s *BillingService) EstimateVideoTaskHold(mode VideoPricingMode, req VideoRequest, cap VideoCapability, pricing *VideoGroupPricing, rate float64) float64 {
	maximum := 0.0
	// Reserve the requested tier and duration bound, not every output the model
	// could generate. Shorter duration tiers can still be more expensive.
	// Settlement rejects any unreserved increase before transferring the video.
	for seconds := max(1, cap.MinDurationSec); seconds <= cap.NormalizeDuration(req.DurationSec); seconds++ {
		candidate := req
		candidate.DurationSec = seconds
		if pricing != nil && pricing.Strict && requireExplicitVideoPrice(pricing, candidate) != nil {
			continue
		}
		cost, _ := s.CalculateVideoRequestCost(mode, candidate, pricing, rate)
		maximum = math.Max(maximum, cost.ActualCost)
	}
	return QuantizeUsageBillingAmount(maximum)
}
