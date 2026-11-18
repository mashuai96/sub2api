package service

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVideoPriceRuleRequiresExplicitJSONPrice(t *testing.T) {
	for _, payload := range []string{
		`{"mode":"per_second"}`,
		`{"mode":"per_second","unit_price":null}`,
		`{"mode":"per_second","unit_price":""}`,
		`{"mode":"per_second","unit_price":"0"}`,
		`{"mode":"per_second","unit_price":false}`,
		`null`,
	} {
		t.Run(payload, func(t *testing.T) {
			var rule VideoPriceRule
			require.Error(t, json.Unmarshal([]byte(payload), &rule))
		})
	}
	for _, tc := range []struct {
		name  string
		price float64
	}{{"explicit_free", 0}, {"priced", 0.1}} {
		t.Run(tc.name, func(t *testing.T) {
			yes, multiplier := true, 1.5
			original := VideoPriceRule{Model: "video", Mode: VideoPricingPerSecond, UnitPrice: tc.price, HasReferenceVideo: &yes, PriceMultiplier: &multiplier}
			encoded, err := json.Marshal(original)
			require.NoError(t, err)
			var decoded VideoPriceRule
			require.NoError(t, json.Unmarshal(encoded, &decoded))
			require.Equal(t, original, decoded)
			require.NoError(t, ValidateVideoPriceRules([]VideoPriceRule{decoded}))
		})
	}
}

func TestVideoReferenceMultiplierIndependentOfAudio(t *testing.T) {
	yes, no, factor, base := true, false, 1.5, 0.1
	billing := &BillingService{}
	pricing := &VideoGroupPricing{Mode: VideoPricingPerSecond, Strict: true, Price720P: &base,
		Rules: []VideoPriceRule{{Model: "video", Mode: VideoPricingPerSecond, Resolution: "720p", UnitPrice: base, HasReferenceVideo: &yes, PriceMultiplier: &factor}}}
	capability := VideoCapability{MinDurationSec: 5, MaxDurationSec: 5, DefaultDurationSec: 5, Resolutions: []string{"720p"}}
	for _, tc := range []struct {
		name   string
		audio  *bool
		videos []string
		images []string
		want   float64
	}{
		{"reference_audio_omitted", nil, []string{"video"}, nil, 0.75},
		{"reference_audio_off", &no, []string{"video"}, nil, 0.75},
		{"reference_audio_on", &yes, []string{"video"}, nil, 0.75},
		{"multiple_videos_one_multiplier", nil, []string{"video", "other"}, nil, 0.75},
		{"image_only", nil, nil, []string{"image"}, 0.5},
		{"text_only", nil, nil, nil, 0.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := VideoRequest{Model: "video", DurationSec: 5, Resolution: "720p", ReferenceVideos: tc.videos, ReferenceURLs: tc.images, GenerateAudio: tc.audio}
			cost, mode := billing.CalculateVideoRequestCost(pricing.Mode, req, pricing, 0.5)
			require.Equal(t, VideoPricingPerSecond, mode)
			require.InDelta(t, tc.want, cost.TotalCost, 1e-9)
			require.InDelta(t, tc.want*0.5, cost.ActualCost, 1e-9)
			require.InDelta(t, tc.want*0.5, billing.EstimateVideoTaskHold(pricing.Mode, req, capability, pricing, 0.5), 1e-9)
		})
	}
	frozen, err := billing.freezeVideoPricing("video", pricing)
	require.NoError(t, err)
	*pricing.Rules[0].PriceMultiplier = 3
	req := VideoRequest{Model: "video", DurationSec: 5, Resolution: "720p", ReferenceVideos: []string{"video"}}
	cost, _ := billing.CalculateVideoRequestCost(frozen.Mode, req, frozen, 1)
	require.InDelta(t, 0.75, cost.ActualCost, 1e-9)
}
