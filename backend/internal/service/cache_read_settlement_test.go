//go:build unit

package service

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// These amounts are independently worked from the fixture's raw provider usage:
// 233 ordinary input, 125312 cached input and 40 output tokens. Removing two
// cache percentage points reclassifies 2511 tokens, without changing output or
// total input. A 0.2 customer multiplier and 0.1 account multiplier stay separate.
func TestCacheReadSettlementKeepsCustomerAndAccountAmountsSeparate(t *testing.T) {
	for _, protocol := range []string{PlatformOpenAI, PlatformAnthropic} {
		for _, pricing := range []string{"no_channel", "channel_price", "model_price"} {
			for _, currency := range []struct {
				name, unit                               string
				rate, rawCost, billedCost, charge, quota float64
			}{
				{"USD", "USD", 7.5, .01339720, .01816810, .00363362, .00133972},
				{"CNY", "CNY", 7.5, .10047900, .13626075, .02725215, .01004790},
			} {
				t.Run(protocol+"/"+pricing+"/"+currency.name, func(t *testing.T) {
					settlement := BillingSettlementConfig{Currency: currency.unit, USDToCNYRate: currency.rate}
					original, originalCommand := recordCacheAccountCostFixture(t, protocol, pricing, "subtract", false, false, false, settlement)
					billed, command := recordCacheAccountCostFixture(t, protocol, pricing, "subtract", true, false, false, settlement)
					exempt, exemptCommand := recordCacheAccountCostFixture(t, protocol, pricing, "subtract", true, true, false, settlement)
					require.InDelta(t, currency.rawCost, original.TotalCost, 1e-12)
					require.InDelta(t, currency.billedCost, billed.TotalCost, 1e-12)
					require.InDelta(t, currency.charge, billed.ActualCost, 1e-12)
					require.NotNil(t, billed.AccountStatsCost)
					require.InDelta(t, currency.rawCost, *billed.AccountStatsCost, 1e-12)
					require.InDelta(t, currency.quota, command.AccountQuotaCost, 1e-12)
					require.InDelta(t, currency.charge, command.BalanceCost, 1e-12)
					require.Equal(t, command.BalanceCost, command.APIKeyQuotaCost)
					require.Equal(t, command.BalanceCost, command.PlatformQuotaCost)
					require.Equal(t, 2744, billed.InputTokens)
					require.Equal(t, 122801, billed.CacheReadTokens)
					require.Equal(t, 125545, billed.InputTokens+billed.CacheReadTokens+billed.CacheCreationTokens)
					require.Equal(t, 40, billed.OutputTokens)
					require.Nil(t, exempt.CacheReadBilling)
					require.Equal(t, original.TotalCost, exempt.TotalCost)
					require.Equal(t, original.ActualCost, exempt.ActualCost)
					require.Equal(t, originalCommand.AccountQuotaCost, exemptCommand.AccountQuotaCost)

					// The queued settlement must carry the exact two amounts and
					// audit evidence; changing currency later cannot reprice it.
					payload, err := json.Marshal(UsageBillingEvent{Version: 1, Command: *command, Usage: *billed})
					require.NoError(t, err)
					var receipt UsageBillingEvent
					require.NoError(t, json.Unmarshal(payload, &receipt))
					require.Equal(t, command.BalanceCost, receipt.Command.BalanceCost)
					require.Equal(t, command.AccountQuotaCost, receipt.Command.AccountQuotaCost)
					require.Equal(t, billed.CacheReadBilling, receipt.Usage.CacheReadBilling)
				})
			}
		}
	}
}
