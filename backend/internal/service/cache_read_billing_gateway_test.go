//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCacheReadBillingGatewaysUseOneImmutableClassification(t *testing.T) {
	for _, protocol := range []string{"openai", "anthropic"} {
		for _, mode := range []string{"cap", "multiplier", "subtract"} {
			for _, exempt := range []bool{false, true} {
				t.Run(protocol+"/"+mode, func(t *testing.T) {
					account := &Account{ID: 3, Platform: protocol, Type: AccountTypeAPIKey, Extra: map[string]any{
						CacheReadPolicyEnabledKey: true, "cache_read_mode": mode, "cache_read_ratio_percent": 70,
						"cache_read_multiplier_min": .75, "cache_read_multiplier_max": .75, "cache_read_subtract_min_percent": 15, "cache_read_subtract_max_percent": 15,
					}}
					if exempt {
						account.Extra[CacheReadExemptUserIDsKey] = []int64{5}
					} else {
						account.Extra[CacheReadExemptUserIDsKey] = []int64{5005}
					}
					usageRepo := &openAIRecordUsageLogRepoStub{inserted: true}
					billingRepo := &openAIRecordUsageBillingRepoStub{}
					userRepo, subRepo := &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}
					key, user := &APIKey{ID: 4, Quota: 100}, &User{ID: 5}
					var record func() error
					if protocol == "openai" {
						svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, userRepo, subRepo, nil)
						result := &OpenAIForwardResult{RequestID: "policy-event", Model: "gpt-5.1", Duration: time.Second, Usage: OpenAIUsage{InputTokens: 10500, CacheReadInputTokens: 8000, CacheCreationInputTokens: 500, OutputTokens: 10}}
						original := *result
						record = func() error {
							err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Result: result, Account: account, APIKey: key, User: user})
							require.Equal(t, original, *result)
							return err
						}
					} else {
						svc := newGatewayRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, userRepo, subRepo)
						result := &ForwardResult{RequestID: "policy-event", Model: "claude-sonnet-4", Duration: time.Second, Usage: ClaudeUsage{InputTokens: 2000, CacheReadInputTokens: 8000, CacheCreationInputTokens: 500, OutputTokens: 10}}
						original := *result
						record = func() error {
							err := svc.RecordUsage(context.Background(), &RecordUsageInput{Result: result, Account: account, APIKey: key, User: user})
							require.Equal(t, original, *result)
							return err
						}
					}
					require.NoError(t, record())
					want := map[string]int{"cap": 7000, "multiplier": 6000, "subtract": 6500}[mode]
					log := usageRepo.lastLog
					if exempt {
						want = 8000
						require.Nil(t, log.CacheReadBilling)
					} else {
						require.NotNil(t, log.CacheReadBilling)
						require.Equal(t, 8000, log.CacheReadBilling.Original.CacheRead)
						require.Equal(t, log.RequestID, log.CacheReadBilling.EventID)
					}
					require.Equal(t, want, log.CacheReadTokens)
					require.Equal(t, 10000-want, log.InputTokens)
					require.Equal(t, 500, log.CacheCreationTokens)
					require.Equal(t, log.RequestID, billingRepo.lastCmd.RequestID)
					require.Equal(t, log.InputTokens, billingRepo.lastCmd.InputTokens)
					require.Equal(t, log.CacheReadTokens, billingRepo.lastCmd.CacheReadTokens)
					require.Equal(t, log.ActualCost, billingRepo.lastCmd.BalanceCost)
					first := *billingRepo.lastCmd
					require.NoError(t, record())
					require.Equal(t, first.RequestFingerprint, billingRepo.lastCmd.RequestFingerprint)
					require.Equal(t, log.CacheReadBilling, usageRepo.lastLog.CacheReadBilling)
				})
			}
		}
	}
}

func TestCacheReadBillingUnavailableUsageDoesNotCharge(t *testing.T) {
	logs := &openAIRecordUsageLogRepoStub{}
	bills := &openAIRecordUsageBillingRepoStub{}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, bills, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Result: &OpenAIForwardResult{UsageUnavailable: true}, Account: &Account{Extra: map[string]any{CacheReadPolicyEnabledKey: true}}})
	require.Error(t, err)
	require.Zero(t, bills.calls)
	require.Zero(t, logs.calls)
}

func TestCacheReadBillingPreexistingConversions(t *testing.T) {
	t.Run("BPS write tokens become ordinary input before subtract", func(t *testing.T) {
		svc, logs, bills := managedBPSBillingUsageService()
		account := managedBPSBillingParent(true)
		account.Extra[CacheReadPolicyEnabledKey] = true
		account.Extra["cache_read_mode"] = "subtract"
		account.Extra["cache_read_subtract_min_percent"] = 15
		account.Extra["cache_read_subtract_max_percent"] = 15
		result := &OpenAIForwardResult{RequestID: "cache-bps", Model: "gpt-6-astra", UpstreamEndpoint: "/basispoints/api/responses",
			Usage: OpenAIUsage{InputTokens: 20000, CacheReadInputTokens: 8000, CacheCreationInputTokens: 10000}}
		original := *result
		require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Result: result, Account: account, APIKey: &APIKey{ID: 4}, User: &User{ID: 5}}))
		require.Equal(t, original, *result)
		require.Equal(t, 7000, logs.lastLog.InputTokens)
		require.Equal(t, 13000, logs.lastLog.CacheReadTokens)
		require.Zero(t, logs.lastLog.CacheCreationTokens)
		require.Equal(t, 12000, logs.lastLog.CacheReadBilling.Before.Input)
		require.Equal(t, 2000, logs.lastLog.CacheReadBilling.Original.Input)
		require.Equal(t, 13000, bills.lastCmd.CacheReadTokens)
	})
	t.Run("forced cache retains original multiplier reference", func(t *testing.T) {
		logs, bills := &openAIRecordUsageLogRepoStub{inserted: true}, &openAIRecordUsageBillingRepoStub{}
		svc := newGatewayRecordUsageServiceWithBillingRepoForTest(logs, bills, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{})
		account := &Account{ID: 3, Platform: PlatformAnthropic, Extra: map[string]any{CacheReadPolicyEnabledKey: true,
			"cache_read_mode": "multiplier", "cache_read_multiplier_min": .75, "cache_read_multiplier_max": .75}}
		result := &ForwardResult{RequestID: "cache-force", Model: "claude-sonnet-4", Usage: ClaudeUsage{InputTokens: 2000, CacheReadInputTokens: 8000}}
		original := *result
		require.NoError(t, svc.RecordUsage(context.Background(), &RecordUsageInput{Result: result, Account: account,
			APIKey: &APIKey{ID: 4}, User: &User{ID: 5}, ForceCacheBilling: true}))
		require.Equal(t, original, *result)
		require.Equal(t, 6000, logs.lastLog.CacheReadTokens)
		require.Equal(t, 4000, logs.lastLog.InputTokens)
		require.Equal(t, 10000, logs.lastLog.CacheReadBilling.Before.CacheRead)
	})
}

func TestCacheReadBillingNonTokenMediaUnaffected(t *testing.T) {
	for _, video := range []bool{false, true} {
		t.Run(map[bool]string{false: "image", true: "video"}[video], func(t *testing.T) {
			logs := &openAIRecordUsageLogRepoStub{inserted: true}
			svc := newOpenAIRecordUsageServiceForTest(logs, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
			price, groupID := .2, int64(12)
			group := &Group{ID: groupID, RateMultiplier: 1, ImagePrice1K: &price, VideoPrice480P: &price}
			result := &OpenAIForwardResult{RequestID: "cache-media", Model: "gpt-image-2", ImageCount: 1, ImageSize: "1K",
				Usage: OpenAIUsage{InputTokens: 10000, CacheReadInputTokens: 8000}}
			if video {
				result.Model, result.ImageCount, result.VideoCount = "grok-imagine-video-1.5", 0, 1
				result.VideoResolution, result.VideoDurationSeconds = "480p", 1
			}
			require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Result: result,
				Account: &Account{ID: 3, Extra: map[string]any{CacheReadPolicyEnabledKey: true, "cache_read_ratio_percent": 0}},
				APIKey:  &APIKey{ID: 4, GroupID: &groupID, Group: group}, User: &User{ID: 5}}))
			require.Nil(t, logs.lastLog.CacheReadBilling)
			require.Equal(t, 8000, logs.lastLog.CacheReadTokens)
			require.InDelta(t, .2, logs.lastLog.ActualCost, 1e-9)
		})
	}
}

func TestCacheReadBillingInvalidUsageCannotCharge(t *testing.T) {
	for _, usage := range []OpenAIUsage{{InputTokens: 1, CacheReadInputTokens: 2}, {InputTokens: 10, CacheReadInputTokens: -1}, {InputTokens: 10, OutputTokens: -1}} {
		logs, bills := &openAIRecordUsageLogRepoStub{inserted: true}, &openAIRecordUsageBillingRepoStub{}
		svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, bills, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
		err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Result: &OpenAIForwardResult{RequestID: "cache-invalid", Model: "gpt-5.1", Usage: usage},
			Account: &Account{ID: 3, Extra: map[string]any{CacheReadPolicyEnabledKey: true}}, APIKey: &APIKey{ID: 4}, User: &User{ID: 5}})
		require.Error(t, err)
		require.Zero(t, bills.calls)
		require.Zero(t, logs.calls)
	}
}
