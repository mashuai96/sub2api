package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/extractionrisk"
	"github.com/stretchr/testify/require"
)

func TestExtractionRouteCannotReusePreviousAccount(t *testing.T) {
	slot := &extractionrisk.Slot{}
	p := &extractionrisk.Permit{TargetGroupID: 2, GroupID: 1, ProtectedGroupIDs: []int64{1, 3}, ActionID: "risk-1"}
	slot.Set(p)
	ctx := extractionrisk.WithSlot(context.Background(), slot)
	g := int64(1)
	id, session, err := extractionRoute(ctx, &g, "", "original", "m", PlatformOpenAI)
	require.NoError(t, err)
	require.Equal(t, int64(2), *id)
	require.NotEqual(t, "original", session)
	_, _, err = extractionRoute(ctx, &g, "resp_old", "original", "m", PlatformOpenAI)
	require.Error(t, err)
	require.False(t, extractionTargetAccountAllowed(p, &Account{Platform: PlatformOpenAI, GroupIDs: []int64{2, 3}}))
	require.True(t, extractionTargetAccountAllowed(p, &Account{Platform: PlatformOpenAI, GroupIDs: []int64{2}}))
}

func TestExtractionIsolationCannotAddAccountSurchargeOrCacheRewrite(t *testing.T) {
	multiplier := 7.0
	a := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, GroupRateMultiplier: &multiplier, Extra: map[string]any{CacheReadPolicyEnabledKey: true, OpenAIResponseTierBillingEnabledKey: true, "unrelated": true}}
	slot := &extractionrisk.Slot{}
	slot.Set(&extractionrisk.Permit{TargetGroupID: 2})
	ctx := extractionrisk.WithSlot(context.Background(), slot)
	b := extractionCustomerBillingAccount(ctx, a)
	require.Equal(t, 1.0, b.UserGroupRateMultiplier())
	require.False(t, CacheReadPolicyFromExtra(b.Extra).Enabled)
	require.NotEqual(t, true, b.Extra[OpenAIResponseTierBillingEnabledKey])
	require.Equal(t, true, b.Extra["unrelated"])
	require.Equal(t, 7.0, a.UserGroupRateMultiplier())
	require.Equal(t, true, a.Extra[CacheReadPolicyEnabledKey])
	require.Equal(t, "priority", ResolveOpenAIServiceTierBilling(b, "priority", "default").Billing)
	require.Same(t, a, extractionCustomerBillingAccount(context.Background(), a))
}
