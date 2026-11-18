package dto

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUsageViewHidesInternalTierWithoutChangingVideoBilling(t *testing.T) {
	tier, resolution, quality := "internal-tier", "720p", "standard"
	duration := 5
	log := &service.UsageLog{BillingTier: &tier, VideoCount: 1,
		VideoResolution: &resolution, VideoQuality: &quality, VideoDurationSeconds: &duration,
		TotalCost: 4.25, ActualCost: 6.375, RateMultiplier: 1.5}
	for _, visible := range []bool{false, true} {
		user := UsageLogFromServiceForUser(log, visible)
		body, err := json.Marshal(user)
		require.NoError(t, err)
		require.NotContains(t, string(body), "billing_tier")
		require.NotContains(t, string(body), "video_billing_mode")
		require.Equal(t, 1, user.VideoCount)
		require.Equal(t, &resolution, user.VideoResolution)
		require.Equal(t, &duration, user.VideoDurationSeconds)
		require.Equal(t, &quality, user.VideoQuality)
		require.Equal(t, log.TotalCost, user.TotalCost)
		require.Equal(t, log.ActualCost, user.ActualCost)
		require.Equal(t, log.RateMultiplier, user.RateMultiplier)
	}
	require.Equal(t, &tier, UsageLogFromServiceAdmin(log).BillingTier)
	require.Equal(t, &tier, log.BillingTier)
}

func TestUsageVideoBillingUnitPreservesHistoricalPricingAndPrivacy(t *testing.T) {
	for _, tc := range []struct {
		name, tier, mode, media, want string
		count                         int
	}{
		{name: "seconds", tier: "per_second", mode: "video", count: 1, want: "per_second"},
		{name: "requests", tier: "per_request", mode: "video", count: 1, want: "per_request"},
		{name: "video_count_only", tier: "per_second", count: 1, want: "per_second"},
		{name: "video_category_only", tier: "per_request", mode: "video", want: "per_request"},
		{name: "video_media_only", tier: "per_second", media: "video", want: "per_second"},
		{name: "no_recorded_unit", mode: "video", count: 1},
		{name: "internal_tier", tier: "private-price-name", mode: "video", count: 1},
		{name: "text_request", tier: "per_request", mode: "per_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log := &service.UsageLog{BillingMode: &tc.mode, BillingTier: &tc.tier, MediaType: &tc.media,
				VideoCount: tc.count, TotalCost: 2.4, ActualCost: 3.6, RateMultiplier: 1.5,
				Group: &service.Group{VideoPricingMode: "changed-after-settlement"}}
			admin := UsageLogFromServiceAdmin(log)
			for _, visible := range []bool{false, true} {
				user := UsageLogFromServiceForUser(log, visible)
				body, err := json.Marshal(user)
				require.NoError(t, err)
				require.NotContains(t, string(body), "billing_tier")
				require.NotContains(t, string(body), "private-price-name")
				if tc.want == "" {
					require.NotContains(t, string(body), "video_billing_mode")
					require.Nil(t, admin.VideoBillingMode)
				} else {
					require.Equal(t, tc.want, *user.VideoBillingMode)
					require.Equal(t, user.VideoBillingMode, admin.VideoBillingMode)
				}
				require.Equal(t, log.TotalCost, user.TotalCost)
				require.Equal(t, log.ActualCost, user.ActualCost)
			}
			require.Equal(t, &tc.tier, admin.BillingTier)
			require.Equal(t, tc.tier, *log.BillingTier)
		})
	}
}
