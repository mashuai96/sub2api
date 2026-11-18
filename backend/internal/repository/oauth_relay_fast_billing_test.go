//go:build unit

package repository

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestOAuthRelayFastBillingSurvivesSchedulerProjection(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		projected := filterSchedulerExtra(map[string]any{service.OpenAIOAuthRelayFastBillingKey: enabled})
		account := &service.Account{Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Extra: projected}
		got := service.ResolveOpenAIServiceTierBilling(account, "priority", "default")
		// sub_ms keeps request-tier Fast by default; the relay flag changes its audit source.
		require.Equal(t, "priority", got.Billing)
		require.Equal(t, enabled, got.OAuthRelayFast)
		require.Equal(t, !enabled, got.RequestBilling)
	}
}
