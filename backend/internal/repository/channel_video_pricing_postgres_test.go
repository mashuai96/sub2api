//go:build video_integration

package repository

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestChannelVideoPricingPostgres(t *testing.T) {
	dsn := os.Getenv("VIDEO_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("isolated PostgreSQL DSN required")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	var name string
	require.NoError(t, db.QueryRow("SELECT current_database()").Scan(&name))
	require.True(t, strings.HasPrefix(name, "sub_ms_video_test_"))
	require.NoError(t, ApplyMigrations(ctx, db))
	var gid int64
	require.NoError(t, db.QueryRow(`INSERT INTO groups(name,platform,status,video_price_720p,video_rate_independent,video_rate_multiplier) VALUES('channel video fixture','openai','active',999,true,2) RETURNING id`).Scan(&gid))
	ref, factor := true, 1.5
	ch := &service.Channel{Name: "channel video fixture", Status: "active", BillingModelSource: "requested", GroupIDs: []int64{gid},
		ModelPricing: []service.ChannelModelPricing{{Platform: "openai", Models: []string{"video"}, BillingMode: service.BillingModeVideo,
			VideoPriceRules: []service.VideoPriceRule{
				{Mode: service.VideoPricingPerSecond, Resolution: "720p", UnitPrice: 0.1, HasReferenceVideo: &ref, PriceMultiplier: &factor},
				{Mode: service.VideoPricingPerRequest, Resolution: "480p", UnitPrice: 0},
			}}}}
	repo := &channelRepository{db: db}
	require.NoError(t, repo.Create(ctx, ch))
	loaded, err := repo.GetByID(ctx, ch.ID)
	require.NoError(t, err)
	require.Equal(t, ch.ModelPricing[0].VideoPriceRules, loaded.ModelPricing[0].VideoPriceRules)
	all, err := repo.ListAll(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, all)
	pricingRepo := &videoGroupPricingRepository{sql: db}
	p, err := pricingRepo.GetVideoModelPricing(ctx, gid, "VIDEO")
	require.NoError(t, err)
	require.True(t, p.Strict)
	require.Nil(t, p.Price720P)
	require.Len(t, p.Rules, 2)
	require.Equal(t, 2.0, p.RateMultiplier)
	req := service.VideoRequest{Model: "VIDEO", Resolution: "720p", DurationSec: 5, ReferenceVideos: []string{"https://example.invalid/ref.mp4"}}
	cost, _ := (&service.BillingService{}).CalculateVideoRequestCost(p.Mode, req, p, 2)
	require.InDelta(t, 1.5, cost.ActualCost, 1e-10)
	loaded.ModelPricing[0].VideoPriceRules[0].UnitPrice = 0.2
	require.NoError(t, repo.Update(ctx, loaded))
	changed, err := pricingRepo.GetVideoModelPricing(ctx, gid, "video")
	require.NoError(t, err)
	require.Equal(t, 0.2, changed.Rules[0].UnitPrice)
	require.Equal(t, 0.1, p.Rules[0].UnitPrice)
	loaded.Status = "disabled"
	require.NoError(t, repo.Update(ctx, loaded))
	disabled, err := pricingRepo.GetVideoModelPricing(ctx, gid, "video")
	require.NoError(t, err)
	require.Empty(t, disabled.Rules)
	require.Equal(t, 999.0, *disabled.Price720P)
}
