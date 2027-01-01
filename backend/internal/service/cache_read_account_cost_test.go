//go:build unit

package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCacheReadAccountCostUsesOriginalUsage(t *testing.T) {
	for _, protocol := range []string{PlatformOpenAI, PlatformAnthropic} {
		for _, pricing := range []string{"no_channel", "channel_price", "model_price", "custom_price"} {
			for _, mode := range []string{"cap", "multiplier", "subtract"} {
				t.Run(protocol+"/"+pricing+"/"+mode, func(t *testing.T) {
					original, _ := recordCacheAccountCostFixture(t, protocol, pricing, mode, false, false, false)
					billed, command := recordCacheAccountCostFixture(t, protocol, pricing, mode, true, false, false)
					require.NotNil(t, billed.CacheReadBilling)
					require.NotNil(t, billed.AccountStatsCost, "account cost must not fall back to adjusted total_cost")
					originalCost := original.TotalCost
					if original.AccountStatsCost != nil {
						originalCost = *original.AccountStatsCost
					}
					require.InDelta(t, originalCost, *billed.AccountStatsCost, 1e-12)
					require.InDelta(t, QuantizeUsageBillingAmount(originalCost*.1), command.AccountQuotaCost, 1e-12)
					require.Greater(t, billed.ActualCost, original.ActualCost)
					require.Equal(t, billed.ActualCost, command.BalanceCost)
					require.Equal(t, billed.ActualCost, command.APIKeyQuotaCost)
					require.Equal(t, billed.ActualCost, command.PlatformQuotaCost)
					require.Equal(t, billed.InputTokens, command.InputTokens)
					require.Equal(t, billed.CacheReadTokens, command.CacheReadTokens)
					require.Equal(t, 125312, billed.CacheReadBilling.Original.CacheRead)
					if mode == "subtract" && pricing != "custom_price" {
						require.Equal(t, 2744, billed.InputTokens)
						require.Equal(t, 122801, billed.CacheReadTokens)
						require.InDelta(t, .01816810, billed.TotalCost, 1e-12)
						require.InDelta(t, .00363362, billed.ActualCost, 1e-12)
						require.InDelta(t, .01339720, *billed.AccountStatsCost, 1e-12)
						require.InDelta(t, .00133972, command.AccountQuotaCost, 1e-12)
					}

					// Durable delivery must preserve both amounts without recomputing the policy.
					payload, err := json.Marshal(UsageBillingEvent{Version: 1, Command: *command, Usage: *billed})
					require.NoError(t, err)
					var restored UsageBillingEvent
					require.NoError(t, json.Unmarshal(payload, &restored))
					require.Equal(t, billed.AccountStatsCost, restored.Usage.AccountStatsCost)
					require.Equal(t, command.AccountQuotaCost, restored.Command.AccountQuotaCost)
					require.Equal(t, billed.ActualCost, restored.Usage.ActualCost)
				})
			}
		}
	}
}

func TestCacheReadAccountCostExemptAndFreeFast(t *testing.T) {
	for _, pricing := range []string{"no_channel", "channel_price", "model_price", "custom_price"} {
		t.Run(pricing, func(t *testing.T) {
			original, originalCommand := recordCacheAccountCostFixture(t, PlatformOpenAI, pricing, "subtract", false, false, false)
			exempt, exemptCommand := recordCacheAccountCostFixture(t, PlatformOpenAI, pricing, "subtract", true, true, false)
			require.Nil(t, exempt.CacheReadBilling)
			require.Equal(t, original.TotalCost, exempt.TotalCost)
			require.Equal(t, original.ActualCost, exempt.ActualCost)
			require.Equal(t, original.AccountStatsCost, exempt.AccountStatsCost)
			require.Equal(t, originalCommand.AccountQuotaCost, exemptCommand.AccountQuotaCost)

			priority, _ := recordCacheAccountCostFixture(t, PlatformOpenAI, pricing, "subtract", false, false, false)
			fast, fastCommand := recordCacheAccountCostFixture(t, PlatformOpenAI, pricing, "subtract", true, false, true)
			priorityCost := priority.TotalCost
			if priority.AccountStatsCost != nil {
				priorityCost = *priority.AccountStatsCost
			}
			require.NotNil(t, fast.AccountStatsCost)
			require.InDelta(t, priorityCost, *fast.AccountStatsCost, 1e-12)
			require.InDelta(t, QuantizeUsageBillingAmount(priorityCost*.1), fastCommand.AccountQuotaCost, 1e-12)
			require.Equal(t, "priority", *fast.ServiceTier)
			require.InDelta(t, .00363362, fast.ActualCost, 1e-12, "Free Fast still uses adjusted Standard customer pricing")
		})
	}
}

func TestCacheReadAccountCostKeepsCacheWriteTTL(t *testing.T) {
	for _, protocol := range []string{PlatformOpenAI, PlatformAnthropic} {
		t.Run(protocol, func(t *testing.T) {
			logs, bills := &openAIRecordUsageLogRepoStub{inserted: true}, &openAIRecordUsageBillingRepoStub{}
			account := &Account{ID: 3, Platform: protocol, Type: AccountTypeAPIKey, Extra: map[string]any{
				CacheReadPolicyEnabledKey: true, "cache_read_mode": "subtract",
				"cache_read_subtract_min_percent": 2, "cache_read_subtract_max_percent": 2,
			}}
			groupID := int64(10)
			key := &APIKey{ID: 4, GroupID: &groupID, Group: &Group{ID: groupID, Platform: protocol, RateMultiplier: .2}}
			cs := newTestChannelServiceForStats(t, &Channel{ID: 1, Status: StatusActive}, groupID, protocol)
			user := &User{ID: 5}
			var original *CostBreakdown
			var err error
			if protocol == PlatformOpenAI {
				svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, bills, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
				svc.channelService = cs
				original, err = svc.billingService.CalculateCost("gpt-6-luna", UsageTokens{
					InputTokens: 1000, CacheReadTokens: 8000, OutputTokens: 40,
					CacheCreationTokens: 300, CacheCreation30mTokens: 100, CacheCreation12hTokens: 200,
				}, 1)
				require.NoError(t, err)
				result := &OpenAIForwardResult{RequestID: "cache-account-ttl", Model: "gpt-6-luna", Usage: OpenAIUsage{
					InputTokens: 9300, CacheReadInputTokens: 8000, OutputTokens: 40,
					CacheCreationInputTokens: 300, CacheCreation30mInputTokens: 100, CacheCreation12hInputTokens: 200,
				}}
				require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Result: result, Account: account, APIKey: key, User: user}))
			} else {
				svc := newGatewayRecordUsageServiceWithBillingRepoForTest(logs, bills, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{})
				svc.channelService = cs
				original, err = svc.billingService.CalculateCost("claude-sonnet-4", UsageTokens{
					InputTokens: 1000, CacheReadTokens: 8000, OutputTokens: 40,
					CacheCreationTokens: 300, CacheCreation5mTokens: 100, CacheCreation1hTokens: 200,
				}, 1)
				require.NoError(t, err)
				result := &ForwardResult{RequestID: "cache-account-ttl", Model: "claude-sonnet-4", Usage: ClaudeUsage{
					InputTokens: 1000, CacheReadInputTokens: 8000, OutputTokens: 40,
					CacheCreationInputTokens: 300, CacheCreation5mTokens: 100, CacheCreation1hTokens: 200,
				}}
				require.NoError(t, svc.RecordUsage(context.Background(), &RecordUsageInput{Result: result, Account: account, APIKey: key, User: user}))
			}
			require.NotNil(t, logs.lastLog.AccountStatsCost)
			require.InDelta(t, original.TotalCost, *logs.lastLog.AccountStatsCost, 1e-12)
			require.Equal(t, 300, logs.lastLog.CacheCreationTokens)
			require.Equal(t, logs.lastLog.ActualCost, bills.lastCmd.BalanceCost)
		})
	}
}

type cacheAccountQuotaRepo struct {
	AccountRepository
	amount float64
	calls  int
}

func (r *cacheAccountQuotaRepo) IncrementQuotaUsed(_ context.Context, _ int64, cost float64) error {
	r.amount += cost
	r.calls++
	return nil
}

func TestCacheReadAccountCostQuotaAndLegacyFallback(t *testing.T) {
	for _, original := range []float64{0, .01339720} {
		for _, rate := range []float64{0, .1, 1} {
			p := &postUsageBillingParams{
				Cost: &CostBreakdown{TotalCost: .01816810, ActualCost: .00363362}, AccountCost: &original,
				User: &User{ID: 5}, APIKey: &APIKey{ID: 4}, AccountRateMultiplier: rate,
				Account: &Account{ID: 3, Type: AccountTypeAPIKey, Extra: map[string]any{"quota_limit": 100.0}},
			}
			command := buildUsageBillingCommand("cache-account-quota", nil, p)
			require.InDelta(t, QuantizeUsageBillingAmount(original*rate), command.AccountQuotaCost, 1e-12)
			require.Equal(t, .00363362, command.BalanceCost)
			accounts, users := &cacheAccountQuotaRepo{}, &openAIRecordUsageUserRepoStub{}
			postUsageBilling(context.Background(), p, &billingDeps{accountRepo: accounts, userRepo: users})
			require.InDelta(t, original*rate, accounts.amount, 1e-12)
			require.Equal(t, .00363362, users.lastAmount)
			if original == 0 {
				require.Zero(t, accounts.calls, "zero account cost must not fall back to the customer amount")
			}
			for _, simple := range []bool{true} {
				p.SimpleModeKeyRateLimitOnly = simple
				freeCommand := buildUsageBillingCommand("cache-account-free", nil, p)
				require.Zero(t, freeCommand.AccountQuotaCost)
				require.Zero(t, freeCommand.BalanceCost)
			}
		}
	}
}

func recordCacheAccountCostFixture(t *testing.T, protocol, pricing, mode string, enabled, exempt, freeFast bool, settlement ...BillingSettlementConfig) (*UsageLog, *UsageBillingCommand) {
	t.Helper()
	logs, bills := &openAIRecordUsageLogRepoStub{inserted: true}, &openAIRecordUsageBillingRepoStub{}
	model := "gpt-6.1-sol"
	if protocol == PlatformAnthropic {
		model = "claude-sonnet-4"
	}
	bs := newTestBillingServiceWithPrices(map[string]*ModelPricing{model: {
		InputPricePerToken: 2e-6, OutputPricePerToken: 10e-6, CacheReadPricePerToken: .1e-6,
		InputPricePerTokenPriority: 4e-6, OutputPricePerTokenPriority: 20e-6, CacheReadPricePerTokenPriority: .2e-6,
	}})
	if len(settlement) > 0 {
		bs.SetBillingSettlementProvider(&billingSettlementTestProvider{settlement[0]})
	}
	groupID, accountRate := int64(10), .1
	account := &Account{ID: 3, Platform: protocol, Type: AccountTypeAPIKey, RateMultiplier: &accountRate, Extra: map[string]any{
		"quota_limit": 100.0, CacheReadPolicyEnabledKey: enabled, "cache_read_mode": mode,
		"cache_read_ratio_percent": 90, "cache_read_multiplier_min": .9, "cache_read_multiplier_max": .9,
		"cache_read_subtract_min_percent": 2, "cache_read_subtract_max_percent": 2,
	}}
	if exempt {
		account.Extra[CacheReadExemptUserIDsKey] = []int64{5}
	}
	key := &APIKey{ID: 4, Quota: 100, GroupID: &groupID, Group: &Group{ID: groupID, Platform: protocol, RateMultiplier: .2, FreeOpenAIFast: freeFast}}
	user := &User{ID: 5}
	var cs *ChannelService
	if pricing != "no_channel" {
		channel := &Channel{ID: 1, Status: StatusActive, ApplyPricingToAccountStats: pricing == "channel_price"}
		if pricing == "custom_price" {
			channel.AccountStatsPricingRules = []AccountStatsPricingRule{{AccountIDs: []int64{account.ID}, Pricing: []ChannelModelPricing{{
				Models: []string{model}, InputPrice: testPtrFloat64(3e-6), OutputPrice: testPtrFloat64(15e-6), CacheReadPrice: testPtrFloat64(.2e-6),
			}}}}
		}
		cs = newTestChannelServiceForStats(t, channel, groupID, protocol)
	}
	quota := &openAIRecordUsageAPIKeyQuotaStub{}
	if protocol == PlatformOpenAI {
		svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, bills, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
		svc.billingService, svc.channelService = bs, cs
		result := &OpenAIForwardResult{RequestID: "original-account-cost", Model: model, Usage: OpenAIUsage{InputTokens: 125545, OutputTokens: 40, CacheReadInputTokens: 125312}}
		if freeFast {
			tier := "priority"
			result.ServiceTier = &tier
		}
		require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Result: result, Account: account, APIKey: key, User: user, APIKeyService: quota}))
	} else {
		svc := newGatewayRecordUsageServiceWithBillingRepoForTest(logs, bills, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{})
		svc.billingService, svc.channelService = bs, cs
		result := &ForwardResult{RequestID: "original-account-cost", Model: model, Usage: ClaudeUsage{InputTokens: 233, OutputTokens: 40, CacheReadInputTokens: 125312}}
		require.NoError(t, svc.RecordUsage(context.Background(), &RecordUsageInput{Result: result, Account: account, APIKey: key, User: user, APIKeyService: quota}))
	}
	require.NotNil(t, logs.lastLog)
	require.NotNil(t, bills.lastCmd)
	return logs.lastLog, bills.lastCmd
}
