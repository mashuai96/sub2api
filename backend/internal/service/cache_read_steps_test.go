//go:build unit

package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const cacheCompactionFixture = "{\"id\":\"msg_cache\",\"usage\":{\"input_tokens\":100,\"cache_read_input_tokens\":900,\"output_tokens\":10,\"iterations\":[{\"type\":\"message\",\"input_tokens\":33,\"cache_read_input_tokens\":300,\"output_tokens\":4},{\"type\":\"compaction\",\"input_tokens\":200,\"cache_read_input_tokens\":1800,\"output_tokens\":20},{\"type\":\"message\",\"input_tokens\":67,\"cache_read_input_tokens\":600,\"output_tokens\":6}]}}"

func TestCacheReadCompactionWireAndSettlement(t *testing.T) {
	for _, stream := range []bool{false, true} {
		for _, mode := range []string{"subtract", "cap", "multiplier"} {
			t.Run(mode+map[bool]string{true: "/stream", false: "/json"}[stream], func(t *testing.T) {
				extra := map[string]any{CacheReadPolicyEnabledKey: true, "cache_read_mode": mode,
					"cache_read_subtract_min_percent": 2, "cache_read_subtract_max_percent": 2,
					"cache_read_ratio_percent": 88, "cache_read_multiplier_min": .9, "cache_read_multiplier_max": .9}
				c, rec, ctx, account := cacheWireFixture(t, "/v1/messages", extra)
				_, plan, finish := beginCacheReadUsageProjection(ctx, c, account)
				payload := cacheCompactionFixture
				if stream {
					c.Header("Content-Type", "text/event-stream")
					payload = "{\"type\":\"message_delta\",\"usage\":" + gjson.Get(payload, "usage").Raw + "}"
					_, err := c.Writer.WriteString("data: " + payload + "\n\n")
					require.NoError(t, err)
				} else {
					c.Data(200, "application/json", []byte(payload))
				}
				require.NoError(t, finish())
				wire := rec.Body.String()
				if stream {
					wire = wire[6 : len(wire)-2]
				}
				original := *parseClaudeUsageFromResponseBody([]byte(cacheCompactionFixture))
				current := original
				audit, err := settleClaudeCacheRead(plan, account, 957, 458, plan.eventID, original, &current)
				require.NoError(t, err)
				require.Equal(t, 300, audit.Original.Input)
				require.Equal(t, 2700, audit.Original.CacheRead)
				require.Equal(t, 900, original.CacheReadInputTokens)
				require.Equal(t, int64(current.InputTokens), gjson.Get(wire, "usage.input_tokens").Int())
				require.Equal(t, int64(current.CacheReadInputTokens), gjson.Get(wire, "usage.cache_read_input_tokens").Int())
				wireUsage := parseClaudeUsageFromResponseBody([]byte("{\"usage\":" + gjson.Get(wire, "usage").Raw + "}"))
				require.Equal(t, current.compactionBillingTotals(), wireUsage.compactionBillingTotals())
				require.Equal(t, current.compactionBillingSteps(), wireUsage.compactionBillingSteps())
				if mode == "subtract" {
					require.Equal(t, 360, audit.Billed.Input)
					require.Equal(t, 2640, audit.Billed.CacheRead)
					require.Equal(t, int64(294), gjson.Get(wire, "usage.iterations.0.cache_read_input_tokens").Int())
					require.Equal(t, int64(586), gjson.Get(wire, "usage.iterations.2.cache_read_input_tokens").Int())
				}
			})
		}
	}
}

func TestCacheReadCompactionAccountCostsAndBridge(t *testing.T) {
	for _, openai := range []bool{false, true} {
		for _, enabled := range []bool{false, true} {
			t.Run(map[bool]string{true: "openai", false: "anthropic"}[openai]+map[bool]string{true: "/on", false: "/off"}[enabled], func(t *testing.T) {
				logs, bills := &openAIRecordUsageLogRepoStub{inserted: true}, &openAIRecordUsageBillingRepoStub{}
				bs := newTestBillingServiceWithPrices(map[string]*ModelPricing{"claude-sonnet-4": {
					InputPricePerToken: 2e-6, OutputPricePerToken: 10e-6, CacheReadPricePerToken: .1e-6}})
				rate, groupID := .1, int64(10)
				account := &Account{ID: 3, Platform: PlatformAnthropic, Type: AccountTypeAPIKey, RateMultiplier: &rate, Extra: map[string]any{
					"quota_limit": 100.0, CacheReadPolicyEnabledKey: enabled, "cache_read_mode": "subtract",
					"cache_read_subtract_min_percent": 2, "cache_read_subtract_max_percent": 2}}
				user := &User{ID: 5}
				key := &APIKey{ID: 4, GroupID: &groupID, Group: &Group{ID: groupID, Platform: PlatformAnthropic, RateMultiplier: .2}}
				raw := parseClaudeUsageFromResponseBody([]byte(cacheCompactionFixture))
				if openai {
					svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, bills, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
					svc.billingService = bs
					usage, turns, top := claudeUsageForOpenAIBilling(raw)
					result := &OpenAIForwardResult{RequestID: "cache-compaction", Model: "claude-sonnet-4", Usage: usage, TurnUsages: turns, anthropicCompactionTop: top}
					require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Result: result, Account: account, APIKey: key, User: user}))
					require.Equal(t, 2700, result.Usage.CacheReadInputTokens)
					require.Equal(t, 300, result.TurnUsages[0].CacheReadInputTokens)
				} else {
					svc := newGatewayRecordUsageServiceWithBillingRepoForTest(logs, bills, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{})
					svc.billingService = bs
					require.NoError(t, svc.RecordUsage(context.Background(), &RecordUsageInput{Result: &ForwardResult{RequestID: "cache-compaction", Model: "claude-sonnet-4", Usage: *raw}, Account: account, APIKey: key, User: user}))
				}
				wantInput, wantCache, wantCost := 300, 2700, .00117
				if enabled {
					wantInput, wantCache, wantCost = 360, 2640, .001284
				}
				require.Equal(t, wantInput, logs.lastLog.InputTokens)
				require.Equal(t, wantCache, logs.lastLog.CacheReadTokens)
				require.Equal(t, 30, logs.lastLog.OutputTokens)
				require.InDelta(t, wantCost, logs.lastLog.TotalCost, 1e-12)
				require.InDelta(t, wantCost*.2, bills.lastCmd.BalanceCost, 1e-8)
				require.InDelta(t, .00117*.1, bills.lastCmd.AccountQuotaCost, 1e-8)
				if enabled {
					require.InDelta(t, .00117, *logs.lastLog.AccountStatsCost, 1e-12)
				}
			})
		}
	}
}

func TestCacheReadTurnAllocationPreservesTotals(t *testing.T) {
	turns := []OpenAIUsage{{InputTokens: 1000, CacheReadInputTokens: 900, OutputTokens: 10}, {InputTokens: 2000, CacheReadInputTokens: 1800, OutputTokens: 20}}
	got, err := withOpenAICacheReadSteps(turns, UsageTokens{InputTokens: 360, CacheReadTokens: 2640})
	require.NoError(t, err)
	require.Equal(t, 880, got[0].CacheReadInputTokens)
	require.Equal(t, 1760, got[1].CacheReadInputTokens)
	require.Equal(t, 1000, got[0].InputTokens)
	require.Equal(t, 20, got[1].OutputTokens)
	require.Equal(t, 900, turns[0].CacheReadInputTokens)
	image := []OpenAIUsage{{InputTokens: 1000, CacheReadInputTokens: 900, ImageInputTokens: 300}}
	got, err = withOpenAICacheReadSteps(image, UsageTokens{InputTokens: 120, CacheReadTokens: 880, ImageInputUnclassifiedTokens: 300})
	require.NoError(t, err)
	require.Equal(t, 300, got[0].ImageInputTokens)
	require.Equal(t, 300, got[0].billingUsageTokens().ImageInputUnclassifiedTokens)
	_, err = withOpenAICacheReadSteps(turns, UsageTokens{InputTokens: 1, CacheReadTokens: 1})
	require.Error(t, err)
}

func TestCacheReadMultipleTurnCostsKeepOriginalAccountBasis(t *testing.T) {
	for _, free := range []bool{false, true} {
		for _, exempt := range []bool{false, true} {
			t.Run(fmt.Sprintf("free=%t/exempt=%t", free, exempt), func(t *testing.T) {
				record := func(enabled bool) (*UsageLog, *UsageBillingCommand) {
					logs, bills := &openAIRecordUsageLogRepoStub{inserted: true}, &openAIRecordUsageBillingRepoStub{}
					svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, bills, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
					svc.billingService = newTestBillingServiceWithPrices(map[string]*ModelPricing{"gpt-6.1-sol": {
						InputPricePerToken: 2e-6, OutputPricePerToken: 10e-6, CacheReadPricePerToken: .1e-6,
						InputPricePerTokenPriority: 4e-6, OutputPricePerTokenPriority: 20e-6, CacheReadPricePerTokenPriority: .2e-6}})
					rate, groupID := .1, int64(10)
					account := &Account{ID: 3, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, RateMultiplier: &rate, Extra: map[string]any{
						"quota_limit": 100.0, CacheReadPolicyEnabledKey: enabled, "cache_read_mode": "subtract",
						"cache_read_subtract_min_percent": 2, "cache_read_subtract_max_percent": 2}}
					if exempt {
						account.Extra[CacheReadExemptUserIDsKey] = []int64{5}
					}
					key := &APIKey{ID: 4, GroupID: &groupID, Group: &Group{ID: groupID, Platform: PlatformOpenAI, RateMultiplier: .2, FreeOpenAIFast: free, FreeOpenAIUltrafast: free}}
					turns := []OpenAIUsage{
						{InputTokens: 1000, CacheReadInputTokens: 900, OutputTokens: 10, HasBillingServiceTier: true, BillingServiceTier: "priority"},
						{InputTokens: 2000, CacheReadInputTokens: 1800, OutputTokens: 20, HasBillingServiceTier: true, BillingServiceTier: "ultrafast"},
					}
					originalTurns := append([]OpenAIUsage(nil), turns...)
					result := &OpenAIForwardResult{RequestID: "cache-multiturn", Model: "gpt-6.1-sol", Usage: OpenAIUsage{InputTokens: 3000, CacheReadInputTokens: 2700, OutputTokens: 30}, TurnUsages: turns}
					require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Result: result, Account: account, APIKey: key, User: &User{ID: 5}}))
					require.Equal(t, originalTurns, result.TurnUsages)
					require.Equal(t, 2700, result.Usage.CacheReadInputTokens)
					return logs.lastLog, bills.lastCmd
				}
				original, originalBill := record(false)
				adjusted, adjustedBill := record(true)
				require.InDelta(t, adjusted.ActualCost, adjustedBill.BalanceCost, 1e-12)
				require.Equal(t, 30, adjusted.OutputTokens)
				if exempt {
					require.Equal(t, originalBill.AccountQuotaCost, adjustedBill.AccountQuotaCost)
					require.Nil(t, adjusted.CacheReadBilling)
					require.Equal(t, original.TotalCost, adjusted.TotalCost)
					require.Equal(t, original.ActualCost, adjusted.ActualCost)
				} else {
					require.Equal(t, 360, adjusted.InputTokens)
					require.Equal(t, 2640, adjusted.CacheReadTokens)
					require.Greater(t, adjusted.ActualCost, original.ActualCost)
					require.NotNil(t, adjusted.AccountStatsCost)
					accountOriginal := original.TotalCost
					if original.AccountStatsCost != nil {
						accountOriginal = *original.AccountStatsCost
					}
					require.InDelta(t, accountOriginal, *adjusted.AccountStatsCost, 1e-12)
					// Account quota follows the original procurement price, including
					// the existing free-tier account rule, not the customer classification.
					require.InDelta(t, QuantizeUsageBillingAmount(accountOriginal*.1), adjustedBill.AccountQuotaCost, 1e-12)
				}
			})
		}
	}
}

func TestCacheReadCompactionOnlyPreservesEmptyMessage(t *testing.T) {
	raw := parseClaudeUsageFromResponseBody([]byte(`{"usage":{"input_tokens":0,"output_tokens":0,"iterations":[{"type":"compaction","input_tokens":200,"cache_read_input_tokens":1800,"output_tokens":20}]}}`))
	usage, turns, top := claudeUsageForOpenAIBilling(raw)
	restored, err := openAICompactionCacheUsage(&OpenAIForwardResult{Usage: usage, TurnUsages: turns, anthropicCompactionTop: top})
	require.NoError(t, err)
	require.Equal(t, UsageTokens{}, restored.billingUsageTokens())
	require.Equal(t, raw.compactionBillingTotals(), restored.compactionBillingTotals())
	account := &Account{Extra: map[string]any{CacheReadPolicyEnabledKey: true, "cache_read_mode": "subtract", "cache_read_subtract_min_percent": 2, "cache_read_subtract_max_percent": 2}}
	current := *restored
	audit, err := settleClaudeCacheRead(nil, account, 1, 1, "compaction-only", *restored, &current)
	require.NoError(t, err)
	require.Equal(t, UsageTokens{}, current.billingUsageTokens())
	require.Equal(t, 240, audit.Billed.Input)
	require.Equal(t, 1760, audit.Billed.CacheRead)
	require.Equal(t, 20, audit.Billed.Output)
}
