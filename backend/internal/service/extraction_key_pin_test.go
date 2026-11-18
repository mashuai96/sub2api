package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/extractionrisk"
	"github.com/stretchr/testify/require"
)

func keyPinScheduler(t *testing.T) (*OpenAIGatewayService, context.Context, *extractionrisk.Permit, []Account) {
	t.Helper()
	accounts := []Account{
		{ID: 9, Name: "Pinned", Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, Priority: 100, GroupIDs: []int64{1}},
		{ID: 10, Name: "Free alternative", Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 10, Priority: 0, GroupIDs: []int64{1}},
	}
	svc := &OpenAIGatewayService{accountRepo: schedulerTestOpenAIAccountRepo{accounts: accounts},
		cfg: &config.Config{}, cache: &schedulerTestGatewayCache{}, concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{})}
	p := &extractionrisk.Permit{APIKeyID: 11, PinnedAccountID: 9, GroupID: 1}
	slot := &extractionrisk.Slot{}
	slot.Set(p)
	return svc, extractionrisk.WithSlot(context.Background(), slot), p, accounts
}

func TestExtractionKeyPinSchedulerOverridesLoadAndSession(t *testing.T) {
	for _, session := range []string{"", "new-session", "old-session"} {
		t.Run(session, func(t *testing.T) {
			s, ctx, _, _ := keyPinScheduler(t)
			group := int64(1)
			require.NoError(t, s.cache.SetSessionAccountID(ctx, 1, session, 10, time.Hour))
			selection, decision, err := s.SelectAccountWithScheduler(ctx, &group, "", session, "gpt-4.1", nil, OpenAIUpstreamTransportAny, false)
			require.NoError(t, err)
			require.NotNil(t, selection)
			require.Equal(t, int64(9), selection.Account.ID)
			require.Equal(t, "key_pin", decision.Layer)
			if selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
		})
	}
}

func TestExtractionKeyPinNeverFallsBack(t *testing.T) {
	for _, scenario := range []string{"disabled", "wrong-group", "excluded", "wrong-platform", "unknown-history", "other-history", "opaque-history", "guardian"} {
		t.Run(scenario, func(t *testing.T) {
			s, ctx, p, accounts := keyPinScheduler(t)
			group := int64(1)
			req := OpenAIAccountScheduleRequest{GroupID: &group, Platform: PlatformOpenAI, RequestedModel: "gpt-4.1", RequiredTransport: OpenAIUpstreamTransportAny}
			switch scenario {
			case "disabled":
				accounts[0].Schedulable = false
			case "wrong-group":
				accounts[0].GroupIDs = []int64{2}
			case "excluded":
				req.ExcludedIDs = map[int64]struct{}{9: {}}
			case "wrong-platform":
				req.Platform = PlatformAnthropic
			case "unknown-history":
				req.PreviousResponseID = "resp_unknown"
			case "other-history":
				req.PreviousResponseID = "resp_other"
				require.NoError(t, s.getOpenAIWSStateStore().BindResponseAccount(ctx, 1, req.PreviousResponseID, 10, time.Hour))
			case "opaque-history":
				p.Features.Opaque = true
				req.StickyAccountID = 10
			case "guardian":
				req.GuardianParentAccountID = 10
			}
			result, _, handled, err := s.selectExtractionPinnedAccount(ctx, req)
			require.True(t, handled)
			require.Error(t, err)
			require.Nil(t, result)
			var denial *extractionrisk.Denial
			require.ErrorAs(t, err, &denial)
			require.Contains(t, []int{409, 503}, denial.Status)
		})
	}
}

func TestExtractionKeyPinPreservesKnownContextAndQueuesSameAccount(t *testing.T) {
	s, ctx, p, _ := keyPinScheduler(t)
	group := int64(1)
	p.Features.Opaque = true
	require.NoError(t, s.getOpenAIWSStateStore().BindResponseAccount(ctx, 1, "resp_owned", 9, time.Hour))
	s.concurrencyService = NewConcurrencyService(schedulerTestConcurrencyCache{acquireResults: map[int64]bool{9: false, 10: true}})
	result, _, handled, err := s.selectExtractionPinnedAccount(ctx, OpenAIAccountScheduleRequest{GroupID: &group, Platform: PlatformOpenAI, RequestedModel: "gpt-4.1", PreviousResponseID: "resp_owned"})
	require.True(t, handled)
	require.NoError(t, err)
	require.NotNil(t, result.WaitPlan)
	require.Equal(t, int64(9), result.WaitPlan.AccountID)
	require.NoError(t, s.CheckExtractionWSTurn(ctx, nil, result.Account))
	require.ErrorContains(t, s.CheckExtractionWSTurn(ctx, nil, &Account{ID: 10}), "pin_account_mismatch")
}

func TestExtractionKeyPinCrossGroupAuthorization(t *testing.T) {
	for _, allowed := range []bool{false, true} {
		t.Run(fmt.Sprint(allowed), func(t *testing.T) {
			s, ctx, p, accounts := keyPinScheduler(t)
			accounts[0].GroupIDs = []int64{2}
			p.PinAllowCrossGroup = allowed
			group := int64(1)
			selection, _, err := s.SelectAccountWithScheduler(ctx, &group, "", "cross-group", "gpt-4.1", nil, OpenAIUpstreamTransportAny, false)
			if !allowed {
				require.Error(t, err)
				require.Nil(t, selection)
				return
			}
			require.NoError(t, err)
			require.Equal(t, int64(9), selection.Account.ID)
			defer selection.ReleaseFunc()
			require.NoError(t, s.CheckExtractionWSTurn(ctx, nil, selection.Account))
			_, err = s.latestOpenAITurnAccountForGroup(ctx, selection.Account, group, true)
			require.NoError(t, err)
			_, err = s.latestOpenAITurnAccountForGroup(ctx, selection.Account, 3, true)
			require.Error(t, err, "never expand the customer's source group")
			require.False(t, extractionPinAllowsGroup(ctx, &accounts[1], &group))
			accounts[0].Schedulable = false
			require.Error(t, s.CheckExtractionWSTurn(ctx, nil, selection.Account))
		})
	}
}

func TestExtractionKeyPinCrossGroupCustomerBilling(t *testing.T) {
	_, ctx, p, accounts := keyPinScheduler(t)
	p.PinAllowCrossGroup = true
	a := &accounts[0]
	a.GroupIDs = []int64{2}
	a.GroupRateMultiplier = new(3.0)
	a.Extra = map[string]any{CacheReadPolicyEnabledKey: true, OpenAIResponseTierBillingEnabledKey: true, "unrelated": true}
	billed := extractionCustomerBillingAccount(ctx, a)
	require.Nil(t, billed.GroupRateMultiplier)
	require.NotContains(t, billed.Extra, CacheReadPolicyEnabledKey)
	require.NotContains(t, billed.Extra, OpenAIResponseTierBillingEnabledKey)
	require.Equal(t, true, billed.Extra["unrelated"])
	require.Equal(t, true, a.Extra[CacheReadPolicyEnabledKey])
	require.Equal(t, 3.0, *a.GroupRateMultiplier)
	a.GroupIDs = []int64{1}
	require.Same(t, a, extractionCustomerBillingAccount(ctx, a), "same-group pins preserve existing customer cache settings")
}
