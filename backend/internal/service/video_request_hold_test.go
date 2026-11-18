package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVideoUnsupportedResultTierCannotBecome480p(t *testing.T) {
	require.Equal(t, "4k", normalizeVideoTaskResolution(" 4k "))
	require.Equal(t, "720p", normalizeVideoTaskResolution("720P"))
	s, repo, provider, _ := auditVideoFixture(t)
	provider.result.Result.Resolution = normalizeVideoTaskResolution("4k")
	s.uploader = nil
	out, err := s.Get(context.Background(), VideoTaskOwner{UserID: 1, APIKeyID: 1}, "vidtask_audit")
	require.ErrorContains(t, err, "VIDEO_RESULT_INVALID_RESOLUTION")
	require.Nil(t, out)
	require.Nil(t, repo.tasks["vidtask_audit"].UpstreamVideoURL)
}

func TestVideoHoldUsesRequestedGeometryAndDuration(t *testing.T) {
	billing := &BillingService{}
	capability := VideoCapability{MinDurationSec: 2, MaxDurationSec: 15, DefaultDurationSec: 5, Resolutions: []string{"480p", "720p", "1080p"}}
	pricing := &VideoGroupPricing{Strict: true, Rules: []VideoPriceRule{
		{Resolution: "480p", Mode: VideoPricingPerSecond, UnitPrice: .264},
		{Resolution: "720p", Mode: VideoPricingPerSecond, UnitPrice: .456},
		{Resolution: "1080p", Mode: VideoPricingPerSecond, UnitPrice: .864},
	}}
	req := VideoRequest{Model: "wan3.0-video-p", Resolution: "480p", DurationSec: 2}
	require.InDelta(t, .528, billing.EstimateVideoTaskHold(VideoPricingPerSecond, req, capability, pricing, 1), 1e-9)
	req.DurationSec = 0
	require.InDelta(t, 1.32, billing.EstimateVideoTaskHold(VideoPricingPerSecond, req, capability, pricing, 1), 1e-9)
	req.DurationSec = 2
	require.InDelta(t, .264, billing.EstimateVideoTaskHold(VideoPricingPerSecond, req, capability, pricing, .5), 1e-9)
}

func TestVideoHoldPreservesShorterMoreExpensiveTier(t *testing.T) {
	billing := &BillingService{}
	capability := VideoCapability{MinDurationSec: 1, MaxDurationSec: 60, DefaultDurationSec: 5}
	pricing := &VideoGroupPricing{Strict: true, Rules: []VideoPriceRule{
		{Resolution: "720p", MinDuration: 1, MaxDuration: 15, Mode: VideoPricingPerSecond, UnitPrice: .2},
		{Resolution: "720p", MinDuration: 16, MaxDuration: 60, Mode: VideoPricingPerSecond, UnitPrice: .1},
	}}
	req := VideoRequest{Model: "tiered", Resolution: "720p", DurationSec: 20}
	require.InDelta(t, 3, billing.EstimateVideoTaskHold(VideoPricingPerSecond, req, capability, pricing, 1), 1e-9)
}
