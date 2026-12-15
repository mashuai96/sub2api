//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type discountPublisherStub struct {
	UsageLogRepository
	published chan struct{}
}

func (s discountPublisherStub) DiscountStatus(context.Context) (DiscountStatus, error) {
	return DiscountStatus{Enabled: true}, nil
}

func (s discountPublisherStub) PublishDiscount(context.Context, *DiscountAction) (DiscountStatus, error) {
	s.published <- struct{}{}
	return DiscountStatus{}, nil
}

func TestUsageDiscountSchedulerRespectsReplicaRole(t *testing.T) {
	replica := discountPublisherStub{published: make(chan struct{}, 2)}
	for _, runtime := range []config.RuntimeConfig{
		{Role: config.RuntimeRoleFull, DisableBackgroundJobs: true},
		{Role: config.RuntimeRoleGateway},
	} {
		// A replica may serve status reads, but must never touch the timer wheel.
		svc := ProvideUsageService(replica, nil, nil, nil, &config.Config{Runtime: runtime}, &TimingWheelService{})
		status, err := svc.DiscountStatus(context.Background(), nil)
		require.NoError(t, err)
		require.True(t, status.Enabled)
	}
	primary := discountPublisherStub{published: make(chan struct{}, 1)}
	wheel, err := NewTimingWheelService()
	require.NoError(t, err)
	defer wheel.Stop()
	ProvideUsageService(primary, nil, nil, nil, &config.Config{}, wheel)
	select {
	case <-primary.published:
	case <-time.After(6 * time.Second):
		t.Fatal("primary did not refresh an expired policy")
	}
	require.Empty(t, replica.published)
}

type discountReaderStub struct{ UsageLogRepository }

func (discountReaderStub) UsageDiscountRate(context.Context, int64, int64, time.Time, float64) (float64, error) {
	return .1632, nil
}

func TestUsageDiscountOrdinaryTokenOnly(t *testing.T) {
	id := int64(1)
	key := &APIKey{GroupID: &id, Group: &Group{ID: id, RateMultiplier: .17}}
	for _, tc := range []struct {
		name           string
		current, floor float64
		custom         bool
		want           float64
	}{
		{"ordinary", .17, .12, false, .1632}, {"lower manual", .15, .12, false, .15}, {"expensive account", .17, .30, false, .17}, {"price card", .17, .12, true, .17},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := &Account{Extra: map[string]any{AccountCostMultiplierExtraKey: tc.floor}}
			cost := &CostBreakdown{TotalCost: 2, ActualCost: 2 * tc.current, BillingMode: string(BillingModeToken)}
			rate := applyUsageDiscount(context.Background(), discountReaderStub{}, nil, key, &User{ID: 1}, account, time.Now(), cost, tc.current, func() bool { return tc.custom })
			require.Equal(t, tc.want, rate)
			require.Equal(t, 2*tc.want, cost.ActualCost)
			require.Equal(t, 2., cost.TotalCost)
		})
	}
}
