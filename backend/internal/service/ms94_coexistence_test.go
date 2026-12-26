//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/stretchr/testify/require"
)

// MS.94's two changed parser predicates, together with the unchanged validation
// bounds. This reads the actual newly saved JSON, not just the in-memory mode.
func parseMS94PriorityConfig(raw string) (PrioritySchedulingConfig, error) {
	c := DefaultPrioritySchedulingConfig()
	c.ErrorRateWeight = 0
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return c, err
	}
	if !slices.Contains([]string{"experience", "balanced", "profit", "custom"}, c.Mode) {
		return c, errors.New("invalid scheduling mode")
	}
	if c.QualityWeight+c.LatencyWeight+c.LoadWeight+c.CostWeight+c.CacheWeight <= 0 {
		return c, errors.New("at least one weight must be positive")
	}
	return c, ValidatePrioritySchedulingConfig(c)
}

func TestMS94PriorityNewSavesRoundTripThroughOldParser(t *testing.T) {
	for _, tc := range []struct{ input, stored string }{
		{"quality", "experience"}, {"cost", "profit"}, {"balanced", "balanced"},
		{"experience", "experience"}, {"profit", "profit"}, {"custom", "custom"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			repo := &prioritySettingStub{}
			svc := &SettingService{settingRepo: repo}
			c := DefaultPrioritySchedulingConfig()
			c.Enabled, c.Mode = true, tc.input
			wantWeights := c.weights()
			require.NoError(t, svc.SavePrioritySchedulingConfig(t.Context(), c))
			old, err := parseMS94PriorityConfig(repo.value)
			require.NoError(t, err)
			require.Equal(t, tc.stored, old.Mode)
			require.Equal(t, wantWeights, old.weights())
			c.Mode = tc.stored
			require.Equal(t, c, old, "do not normalize weights or any independent policy field")
			newer, err := svc.GetPrioritySchedulingConfig(t.Context())
			require.NoError(t, err)
			require.Equal(t, old, newer)
		})
	}
}

func TestMS94PriorityRejectsZeroSumSaveWithoutChangingBalancedPolicy(t *testing.T) {
	repo := &prioritySettingStub{}
	svc := &SettingService{settingRepo: repo}
	baseline := DefaultPrioritySchedulingConfig()
	baseline.Enabled = true
	require.NoError(t, svc.SavePrioritySchedulingConfig(t.Context(), baseline))
	original := repo.value
	for _, mode := range []string{"quality", "cost", "balanced", "experience", "profit", "custom"} {
		c := baseline
		c.Mode = mode
		c.QualityWeight, c.LatencyWeight, c.LoadWeight, c.CostWeight, c.CacheWeight = 0, 0, 0, 0, 0
		require.ErrorContains(t, svc.SavePrioritySchedulingConfig(t.Context(), c), "at least one weight")
		require.Equal(t, original, repo.value)
	}
	got, err := svc.GetPrioritySchedulingConfig(t.Context())
	require.NoError(t, err)
	require.Equal(t, baseline, got)
}

type ms94ReversalRepo struct {
	AffiliateRepository
	calls int
	order *int64
	plan  []AffiliateReversal
}

func (r *ms94ReversalRepo) ReverseAccruals(_ context.Context, _ int64, order *int64, plan AffiliateReversalPlanner) (float64, error) {
	r.calls++
	r.order = order
	rate := 3.0
	r.plan = plan(&AffiliateSummary{AffRebateRatePercent: &rate}, []AffiliateReversibleAccrual{{LedgerID: 1, Amount: 3, Remaining: 3, BaseAmount: 100}})
	return r.plan[0].Amount, nil
}

func TestMS94PublicReversalEntrypointsDoNotAccessLedger(t *testing.T) {
	repo := &ms94ReversalRepo{}
	svc := &AffiliateService{repo: repo}
	amount, err := svc.ReverseInviteRebate(t.Context(), 7, 50)
	require.NoError(t, err)
	require.Zero(t, amount)
	amount, err = svc.ReverseInviteRebateForOrder(t.Context(), 7, 9, .5)
	require.NoError(t, err)
	require.Zero(t, amount)
	require.Zero(t, repo.calls)
}

func TestMS94RetainedInternalReversalImplementation(t *testing.T) {
	// This deliberately exercises the retained new implementation, not the
	// production entrypoint. No mutable compatibility override is introduced.
	repo := &ms94ReversalRepo{}
	svc := &AffiliateService{repo: repo}
	amount, err := svc.reverseInviteRebate(t.Context(), 7, 50)
	require.NoError(t, err)
	require.Equal(t, 1.5, amount)
	require.Nil(t, repo.order)
	amount, err = svc.reverseInviteRebateForOrder(t.Context(), 7, 9, .25)
	require.NoError(t, err)
	require.Equal(t, .75, amount)
	require.Equal(t, int64(9), *repo.order)
	require.Equal(t, 2, repo.calls)
}

func TestMS94AdminRefundStillChangesBalanceWithoutReversal(t *testing.T) {
	reversals := &ms94ReversalRepo{}
	users := &balanceUserRepoStub{userRepoStub: &userRepoStub{user: &User{ID: 7, Balance: 100}}}
	admin := &adminServiceImpl{userRepo: users,
		redeemCodeRepo:   &balanceRedeemRepoStub{redeemRepoStub: &redeemRepoStub{}},
		affiliateService: &AffiliateService{repo: reversals}}
	user, err := admin.UpdateUserBalance(t.Context(), 7, 50, "subtract", "")
	require.NoError(t, err)
	require.Equal(t, 50.0, user.Balance)
	require.Equal(t, []BalanceChange{{Old: 100, New: 50}}, users.changes)
	require.Zero(t, reversals.calls)
}

func TestMS94DeferredPaymentReversalDoesNotOpenTransactionOrAudit(t *testing.T) {
	// A nil Ent client would panic if an unnecessary reversal transaction were
	// opened. Normal refund/balance/order state is covered by the integration test.
	svc := &PaymentService{affiliateService: &AffiliateService{repo: &ms94ReversalRepo{}}}
	svc.reverseAffiliateRebateForRefund(t.Context(), &RefundPlan{
		OrderID: 9, Order: &dbent.PaymentOrder{UserID: 7, Amount: 100}, RefundAmount: 50,
	})
}

func TestMS94NativeIPv6ActivationRejectedBeforeNetworkOrStorage(t *testing.T) {
	svc, store, network := newIPv6Fixture(t)
	settings := svc.settings.(*ipv6TestSettings)
	require.ErrorIs(t, svc.SetAutoAssign(t.Context(), true), ErrMS94Coexistence)
	proxy, err := svc.Allocate(t.Context())
	require.ErrorIs(t, err, ErrMS94Coexistence)
	require.Nil(t, proxy)
	require.Empty(t, settings.values)
	require.Empty(t, store.issued)
	require.Empty(t, network.addresses)
	require.Zero(t, network.adds)
	require.NoError(t, svc.SetAutoAssign(t.Context(), false), "disabling remains safe")
	require.Equal(t, "false", settings.values[settingKeyNativeIPv6AutoAssign])
}

func TestMS94GroupFailoverActivationGuard(t *testing.T) {
	require.ErrorIs(t, checkMS94SharedSettingWrites(map[string]string{SettingKeyAPIKeyGroupFailoverEnabled: "true"}), ErrMS94Coexistence)
	require.NoError(t, checkMS94SharedSettingWrites(map[string]string{SettingKeyAPIKeyGroupFailoverEnabled: "false"}))
	require.NoError(t, checkMS94SharedSettingWrites(map[string]string{SettingKeySiteName: "unchanged-feature-policy"}))
}
