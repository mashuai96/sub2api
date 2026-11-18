//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestChannelVideoPricingSameAsPlazaAndFrozenBilling(t *testing.T) {
	ref, multiplier := true, 1.5
	p := ChannelModelPricing{Platform: "openai", Models: []string{"seedance-test"}, BillingMode: BillingModeVideo,
		VideoPriceRules: []VideoPriceRule{
			{Mode: VideoPricingPerSecond, Resolution: "720p", UnitPrice: 0.1, HasReferenceVideo: &ref, PriceMultiplier: &multiplier},
			{Mode: VideoPricingPerSecond, Resolution: "720p", UnitPrice: 0.1},
		}}
	require.NoError(t, validatePricingEntries([]ChannelModelPricing{p}))
	ch := Channel{ID: 1, Name: "Video", Status: StatusActive, GroupIDs: []int64{1}, ModelPricing: []ChannelModelPricing{p}}
	groups, err := newPlazaService([]Channel{ch}, []Group{{ID: 1, Name: "video", Platform: "openai", RateMultiplier: 2}}, nil).ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, groups, 1)
	require.Len(t, groups[0].Models, 1)
	displayed := groups[0].Models[0].Pricing.VideoPriceRules
	legacy := 999.0
	base := &VideoGroupPricing{Price720P: &legacy, Price1080P: &legacy, MaxInflightPerUser: 3, RateIndependent: true, RateMultiplier: 2}
	actual := ApplyChannelVideoPricing(base, &p, "seedance-test")
	require.Equal(t, displayed, actual.Rules)
	require.Nil(t, actual.Price1080P)
	require.Equal(t, 3, actual.MaxInflightPerUser)
	require.True(t, actual.Strict)
	billing := &BillingService{}
	frozen, err := billing.freezeVideoPricing("seedance-test", actual)
	require.NoError(t, err)
	for _, references := range [][]string{nil, {"https://example.invalid/ref.mp4"}} {
		req := VideoRequest{Model: "seedance-test", Resolution: "720p", DurationSec: 5, ReferenceVideos: references}
		require.NoError(t, requireExplicitVideoPrice(frozen, req))
		cost, mode := billing.CalculateVideoRequestCost(VideoPricingPerSecond, req, frozen, 2)
		require.Equal(t, VideoPricingPerSecond, mode)
		want := 1.0
		if len(references) > 0 {
			want = 1.5
		}
		require.InDelta(t, want, cost.ActualCost, 1e-10)
	}
	require.Error(t, requireExplicitVideoPrice(frozen, VideoRequest{Model: "seedance-test", Resolution: "1080p", DurationSec: 5}))
	p.VideoPriceRules[1].UnitPrice = 123
	*p.VideoPriceRules[0].PriceMultiplier = 99
	require.Equal(t, 0.1, frozen.Rules[1].UnitPrice)
	require.Equal(t, 1.5, *displayed[0].PriceMultiplier)
}

func TestChannelVideoPricingValidation(t *testing.T) {
	base := ChannelModelPricing{Models: []string{"video"}, BillingMode: BillingModeVideo,
		VideoPriceRules: []VideoPriceRule{{Mode: VideoPricingPerRequest, UnitPrice: 0}}}
	require.NoError(t, checkBillingModeRequirements(base))
	for _, modify := range []func(*ChannelModelPricing){
		func(p *ChannelModelPricing) { p.Models = nil },
		func(p *ChannelModelPricing) { p.BillingMode = BillingModeToken },
		func(p *ChannelModelPricing) { p.Models = []string{"video*"} },
		func(p *ChannelModelPricing) { p.VideoPriceRules[0].Model = "other" },
		func(p *ChannelModelPricing) { v := 1.0; p.PerRequestPrice = &v },
		func(p *ChannelModelPricing) { p.TimePricing = &ChannelTimePricing{Timezone: "UTC"} },
	} {
		p := base.Clone()
		modify(&p)
		require.Error(t, checkBillingModeRequirements(p))
	}
	for _, raw := range []string{`{"mode":"per_second"}`, `{"mode":"per_second","unit_price":null}`} {
		var rule VideoPriceRule
		require.Error(t, json.Unmarshal([]byte(raw), &rule))
	}
	require.Error(t, validateAccountStatsPricingRules([]AccountStatsPricingRule{{Pricing: []ChannelModelPricing{base}}}))
}

func TestChannelVideoSpecificationReferenceSurcharge(t *testing.T) {
	ref, ordinary, multiplier := true, false, 1.5
	for _, mode := range []VideoPricingMode{VideoPricingPerSecond, VideoPricingPerRequest} {
		p := ChannelModelPricing{Platform: "openai", Models: []string{"seedance2.5"}, BillingMode: BillingModeVideo}
		for _, resolution := range []string{"480p", "720p"} {
			p.VideoPriceRules = append(p.VideoPriceRules,
				VideoPriceRule{Mode: mode, Resolution: resolution, MinDuration: 4, MaxDuration: 15, UnitPrice: 0.6, HasReferenceVideo: &ref, PriceMultiplier: &multiplier},
				VideoPriceRule{Mode: mode, Resolution: resolution, MinDuration: 4, MaxDuration: 15, UnitPrice: 0.6, HasReferenceVideo: &ordinary})
		}
		require.NoError(t, ValidateChannelVideoPricing(p))
		pricing := ApplyChannelVideoPricing(nil, &p, "seedance2.5")
		for _, resolution := range []string{"480p", "720p"} {
			for _, references := range [][]string{nil, {"https://example.invalid/reference.mp4"}} {
				req := VideoRequest{Model: "seedance2.5", Resolution: resolution, DurationSec: 10, ReferenceVideos: references}
				require.NoError(t, requireExplicitVideoPrice(pricing, req))
				cost, actualMode := (&BillingService{}).CalculateVideoRequestCost(mode, req, pricing, 1)
				want := 0.6
				if mode == VideoPricingPerSecond {
					want *= 10
				}
				if len(references) > 0 {
					want *= 1.5
				}
				require.Equal(t, mode, actualMode)
				require.InDelta(t, want, cost.ActualCost, 1e-10)
			}
		}
		require.Error(t, requireExplicitVideoPrice(pricing, VideoRequest{Model: "seedance2.5", Resolution: "720p", DurationSec: 3}))
		require.Error(t, requireExplicitVideoPrice(pricing, VideoRequest{Model: "seedance2.5", Resolution: "720p", DurationSec: 16}))
	}
}

type channelVideoPricingTestRepo struct {
	groupCalls int
	model      string
	err        error
	pricing    *VideoGroupPricing
}

func (r *channelVideoPricingTestRepo) GetVideoGroupPricing(context.Context, int64) (*VideoGroupPricing, error) {
	r.groupCalls++
	return &VideoGroupPricing{}, nil
}

func (r *channelVideoPricingTestRepo) GetVideoModelPricing(_ context.Context, _ int64, model string) (*VideoGroupPricing, error) {
	r.model = model
	return r.pricing, r.err
}

func TestChannelVideoPricingTaskLoadUsesSubmittedModel(t *testing.T) {
	r := &channelVideoPricingTestRepo{pricing: &VideoGroupPricing{Strict: true}}
	s := &VideoTaskService{pricing: r}
	gid := int64(1)
	p, err := s.loadPricing(context.Background(), &gid, "client-model")
	require.NoError(t, err)
	require.Same(t, r.pricing, p)
	require.Equal(t, "client-model", r.model)
	require.Zero(t, r.groupCalls)
	r.err = errors.New("invalid channel price")
	_, err = s.loadPricing(context.Background(), &gid, "client-model")
	require.ErrorIs(t, err, r.err)
	require.Zero(t, r.groupCalls)
	// Only old tasks without a snapshot keep their pre-channel fallback path.
	_, err = s.loadPricing(context.Background(), &gid)
	require.NoError(t, err)
	require.Equal(t, 1, r.groupCalls)
}
