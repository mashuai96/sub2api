package dto

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestCacheReadCustomerDTOUsesBilledTokensWithoutProcurementAudit(t *testing.T) {
	cost := 0.000117
	log := &service.UsageLog{
		ID: 1, UserID: 2, APIKeyID: 3, AccountID: 4,
		InputTokens: 360, CacheReadTokens: 2640, OutputTokens: 30,
		ActualCost: 0.0002568, AccountStatsCost: &cost,
		CacheReadBilling: &service.CacheReadBillingAudit{
			Version: 1, EventID: "fixture-event",
			Original: service.CacheReadTokenBuckets{Input: 300, CacheRead: 2700, Output: 30},
			Billed:   service.CacheReadTokenBuckets{Input: 360, CacheRead: 2640, Output: 30},
		},
	}
	customer := UsageLogFromServiceForUser(log, true)
	require.Equal(t, 360, customer.InputTokens)
	require.Equal(t, 2640, customer.CacheReadTokens)
	require.Equal(t, 30, customer.OutputTokens)
	raw, err := json.Marshal(customer)
	require.NoError(t, err)
	for _, private := range []string{"cache_read_billing", "account_stats_cost", "procurement_cost_snapshot", "account_rate_multiplier", "fixture-event"} {
		require.NotContains(t, string(raw), private)
	}
	admin := UsageLogFromServiceAdmin(log)
	require.Equal(t, log.CacheReadBilling, admin.CacheReadBilling)
	require.Equal(t, &cost, admin.AccountStatsCost)
}
