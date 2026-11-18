package service

import (
	"context"
	"encoding/json"
	"math"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
)

func cachePolicy(mode string) CacheReadPolicy {
	return CacheReadPolicy{Enabled: true, Mode: mode, Cap: 70, MultiplierMin: .75, MultiplierMax: .75, SubtractMin: 15, SubtractMax: 15}
}

func TestCacheReadPolicyExamples(t *testing.T) {
	for _, tc := range []struct{ input, read, capRead, multiplierRead, subtractRead int }{
		{2000, 8000, 7000, 6000, 6500}, {8000, 2000, 2000, 1500, 500}, {9500, 500, 500, 375, 0},
		{0, 10000, 7000, 7500, 8500}, {10000, 0, 0, 0, 0}, {0, 0, 0, 0, 0},
	} {
		for mode, want := range map[string]int{"cap": tc.capRead, "multiplier": tc.multiplierRead, "subtract": tc.subtractRead} {
			a := CacheReadTokenBuckets{Input: tc.input, CacheRead: tc.read, CacheWrite: 500, Output: 12}
			b, _, err := applyCacheReadSample(cachePolicy(mode), a, a, .5)
			require.NoError(t, err)
			require.Equal(t, want, b.CacheRead)
			require.Equal(t, tc.input+tc.read, b.Input+b.CacheRead)
			require.Equal(t, 500, b.CacheWrite)
			require.Equal(t, 12, b.Output)
		}
	}
}

func TestCacheReadPolicyConversions(t *testing.T) {
	original := CacheReadTokenBuckets{Input: 2000, CacheRead: 8000, CacheWrite: 10000}
	current := CacheReadTokenBuckets{Input: 12000, CacheRead: 8000}
	b, _, err := applyCacheReadSample(cachePolicy("subtract"), original, current, .5)
	require.NoError(t, err)
	require.Equal(t, 7000, b.Input)
	require.Equal(t, 13000, b.CacheRead)
	forced := CacheReadTokenBuckets{CacheRead: 10000}
	b, _, err = applyCacheReadSample(cachePolicy("multiplier"), original, forced, .5)
	require.NoError(t, err)
	require.Equal(t, 6000, b.CacheRead)
	b, _, err = applyCacheReadSample(cachePolicy("subtract"), CacheReadTokenBuckets{Input: 10000}, forced, .5)
	require.NoError(t, err)
	require.Zero(t, b.CacheRead)
	p := cachePolicy("subtract")
	p.SubtractMin = 0
	p.SubtractMax = 0
	b, _, err = applyCacheReadSample(p, original, current, .5)
	require.NoError(t, err)
	require.Equal(t, 16000, b.CacheRead)
	p = cachePolicy("cap")
	p.Cap = 100
	b, _, err = applyCacheReadSample(p, original, current, .5)
	require.NoError(t, err)
	require.Equal(t, current, b)
}

func TestCacheReadPolicyStableSamplingAndEndpoints(t *testing.T) {
	seen := map[int]bool{}
	p := cachePolicy("subtract")
	p.SubtractMin = 10
	p.SubtractMax = 30
	a := CacheReadTokenBuckets{Input: 2000, CacheRead: 8000}
	for i := 0; i < 21; i++ {
		_, n, err := applyCacheReadSample(p, a, a, (float64(i)+.5)/21)
		require.NoError(t, err)
		seen[int(n)] = true
	}
	require.Len(t, seen, 21)
	require.True(t, seen[10])
	require.True(t, seen[30])
	_, n, err := applyCacheReadSample(p, a, a, 1)
	require.NoError(t, err)
	require.Equal(t, 30.0, n)
	u := cacheReadStableSample(3, 4, "event-1")
	require.Equal(t, u, cacheReadStableSample(3, 4, "event-1"))
	require.GreaterOrEqual(t, u, 0.0)
	require.Less(t, u, 1.0)
	require.NotEqual(t, u, cacheReadStableSample(3, 4, "event-2"))
	for _, tc := range []struct{ cap, u, want float64 }{{0, 0, 0}, {0, 1, 20}, {100, 0, 80}, {100, 1, 100}} {
		p = cachePolicy("cap")
		p.Cap = tc.cap
		p.Jitter = 20
		_, n, err = applyCacheReadSample(p, a, a, tc.u)
		require.NoError(t, err)
		require.Equal(t, tc.want, n)
	}
	p = cachePolicy("cap")
	p.Jitter = 10
	_, n, err = applyCacheReadSample(p, a, a, math.NaN())
	require.NoError(t, err)
	require.Equal(t, 70.0, n)
}

func TestCacheReadPolicyConservationAndImageSubsets(t *testing.T) {
	for _, mode := range []string{"cap", "multiplier", "subtract"} {
		for total := 1; total < 101; total++ {
			for read := 0; read <= total; read++ {
				a := CacheReadTokenBuckets{Input: total - read, CacheRead: read, ImageInput: total - read, ImageCacheRead: read}
				b, _, err := applyCacheReadSample(cachePolicy(mode), a, a, .1234)
				require.NoError(t, err)
				require.Equal(t, total, b.Input+b.CacheRead)
				require.Equal(t, total, b.ImageInput+b.ImageCacheRead)
				require.LessOrEqual(t, b.ImageCacheRead, b.CacheRead)
				require.LessOrEqual(t, b.ImageInput, b.Input)
			}
		}
	}
	for _, a := range []CacheReadTokenBuckets{{Input: -1}, {CacheRead: -1}, {Input: math.MaxInt32, CacheRead: 1}, {Input: 2, ImageInput: 3}} {
		_, _, err := applyCacheReadSample(cachePolicy("subtract"), a, a, .5)
		require.Error(t, err)
	}
}

func TestCacheReadPolicyValidationAndDefaultOff(t *testing.T) {
	require.False(t, CacheReadPolicyFromExtra(nil).Enabled)
	require.False(t, CacheReadPolicyFromExtra(map[string]any{"cache_read_mode": "subtract", "cache_read_subtract_min_percent": 15, "cache_read_subtract_max_percent": 15}).Enabled)
	invalid := []map[string]any{
		{CacheReadPolicyEnabledKey: "true"}, {"cache_read_mode": "bad"}, {"cache_read_ratio_percent": -1}, {"cache_read_ratio_percent": "70"},
		{"cache_read_ratio_percent": math.NaN()}, {"cache_read_ratio_jitter_percent": math.Inf(1)},
		{"cache_read_multiplier_min": .8}, {"cache_read_multiplier_min": .9, "cache_read_multiplier_max": .8},
		{"cache_read_subtract_min_percent": 15}, {"cache_read_subtract_min_percent": 0, "cache_read_subtract_max_percent": 100.1},
		{"cache_read_subtract_min_percent": false, "cache_read_subtract_max_percent": 20},
	}
	for _, extra := range invalid {
		require.Error(t, ValidateCacheReadPolicyExtra(extra))
		s := &adminServiceImpl{}
		_, err := s.CreateAccount(context.Background(), &CreateAccountInput{Extra: extra})
		require.Error(t, err)
		_, err = s.UpdateAccount(context.Background(), 1, &UpdateAccountInput{Extra: extra})
		require.Error(t, err)
		require.Error(t, s.UpdateAccountExtra(context.Background(), 1, extra))
		_, err = s.BulkUpdateAccounts(context.Background(), &BulkUpdateAccountsInput{Extra: extra})
		require.Error(t, err)
	}
	extra := map[string]any{"other": "keep", "cache_read_ratio_percent": 80}
	preserveCacheReadPolicyExtra(extra, map[string]any{CacheReadPolicyEnabledKey: true, "cache_read_ratio_percent": 70, "runtime": "old"})
	require.Equal(t, true, extra[CacheReadPolicyEnabledKey])
	require.Equal(t, 80, extra["cache_read_ratio_percent"])
	require.Equal(t, "keep", extra["other"])
	require.NotContains(t, extra, "runtime")
}

func TestCacheReadPolicyPreservesLegacyImageOnlyCache(t *testing.T) {
	original := CacheReadTokenBuckets{Input: 10000, ImageInput: 1000, ImageCacheRead: 2000}
	for _, mode := range []string{"cap", "multiplier", "subtract"} {
		billed, _, err := applyCacheReadSample(cachePolicy(mode), original, original, .5)
		require.NoError(t, err)
		require.Equal(t, original, billed)
	}
	invalid := original
	invalid.ImageCacheRead = 10000
	_, _, err := applyCacheReadSample(cachePolicy("cap"), invalid, invalid, .5)
	require.Error(t, err)
}

func TestCacheReadPolicyAuditReplayAndEventIdentity(t *testing.T) {
	account := &Account{ID: 3, Extra: map[string]any{CacheReadPolicyEnabledKey: true, "cache_read_mode": "subtract", "cache_read_subtract_min_percent": 15, "cache_read_subtract_max_percent": 15}}
	original := UsageTokens{InputTokens: 2000, CacheReadTokens: 8000, CacheCreationTokens: 500, OutputTokens: 10}
	raw := OpenAIUsage{InputTokens: 10500, CacheReadInputTokens: 8000, CacheCreationInputTokens: 500, OutputTokens: 10}
	a, b := original, original
	x, err := applyCacheReadBilling(account, 4, 5, "event-1", original, raw, &a)
	require.NoError(t, err)
	y, err := applyCacheReadBilling(account, 4, 5, "event-1", original, raw, &b)
	require.NoError(t, err)
	require.Equal(t, x, y)
	require.Equal(t, a, b)
	require.Equal(t, 8000, raw.CacheReadInputTokens)
	require.Equal(t, 3500, a.InputTokens)
	require.Equal(t, 6500, a.CacheReadTokens)
	frozen, err := json.Marshal(UsageBillingEvent{Version: 1, Usage: UsageLog{CacheReadBilling: x}})
	require.NoError(t, err)
	account.Extra["cache_read_subtract_max_percent"] = 100
	var replay UsageBillingEvent
	require.NoError(t, json.Unmarshal(frozen, &replay))
	require.Equal(t, 6500, replay.Usage.CacheReadBilling.Billed.CacheRead)
	ctx := context.WithValue(context.WithValue(context.Background(), ctxkey.ClientRequestID, "client"), ctxkey.RequestID, "server")
	require.Equal(t, "local:server", cacheReadBillingEventID(ctx, "upstream", false, true))
	require.Equal(t, "client:client", cacheReadBillingEventID(ctx, "upstream", false, false))
	require.Equal(t, "resp_1", cacheReadBillingEventID(ctx, "resp_1", true, true))
	require.Equal(t, "resp_2", cacheReadBillingEventID(ctx, "resp_2", true, true))
	account.Extra[CacheReadPolicyEnabledKey] = false
	b = original
	x, err = applyCacheReadBilling(account, 4, 5, "", original, raw, &b)
	require.NoError(t, err)
	require.Nil(t, x)
	require.Equal(t, original, b)
}

func TestCacheReadExemptUsersValidationAndPreservation(t *testing.T) {
	for _, value := range []any{nil, "5", []any{0}, []any{-1}, []any{1.5}, []any{"5"}, []any{true},
		[]any{math.NaN()}, []any{math.Inf(1)}, []any{float64(9007199254740992)}, []any{5, 5}, make([]int64, MaxCacheReadExemptUsers+1)} {
		extra := map[string]any{CacheReadPolicyEnabledKey: true, CacheReadExemptUserIDsKey: value}
		require.Error(t, ValidateCacheReadPolicyExtra(extra))
		require.False(t, CacheReadPolicyFromExtra(extra).Enabled)
		s := &adminServiceImpl{}
		_, err := s.CreateAccount(context.Background(), &CreateAccountInput{Extra: extra})
		require.Error(t, err)
		_, err = s.UpdateAccount(context.Background(), 1, &UpdateAccountInput{Extra: extra})
		require.Error(t, err)
		require.Error(t, s.UpdateAccountExtra(context.Background(), 1, extra))
		_, err = s.BulkUpdateAccounts(context.Background(), &BulkUpdateAccountsInput{Extra: extra})
		require.Error(t, err)
	}
	for _, value := range []any{[]any{}, []int64{}, []any{5.0, json.Number("6")}, []int64{5, 6}} {
		require.NoError(t, ValidateCacheReadPolicyExtra(map[string]any{CacheReadExemptUserIDsKey: value}))
	}
	previous := map[string]any{CacheReadPolicyEnabledKey: true, CacheReadExemptUserIDsKey: []int64{5, 6}}
	for _, incoming := range []map[string]any{{"runtime": true}, {CacheReadPolicyEnabledKey: false}} {
		preserveCacheReadPolicyExtra(incoming, previous)
		require.Equal(t, []int64{5, 6}, incoming[CacheReadExemptUserIDsKey])
	}
	clear := map[string]any{CacheReadExemptUserIDsKey: []int64{}}
	preserveCacheReadPolicyExtra(clear, previous)
	require.Empty(t, clear[CacheReadExemptUserIDsKey])
	p := CacheReadPolicyFromExtra(previous)
	require.False(t, p.AppliesToUser(5))
	require.False(t, p.AppliesToUser(6))
	require.True(t, p.AppliesToUser(7))
	p.Enabled = false
	require.False(t, p.AppliesToUser(7))
}

func TestCacheReadExemptUsersBypassAllModesWithoutMutatingUsage(t *testing.T) {
	for _, mode := range []string{"cap", "multiplier", "subtract"} {
		account := &Account{ID: 3, Extra: map[string]any{CacheReadPolicyEnabledKey: true, CacheReadExemptUserIDsKey: []int64{5},
			"cache_read_mode": mode, "cache_read_ratio_percent": 0, "cache_read_multiplier_min": 0, "cache_read_multiplier_max": 0,
			"cache_read_subtract_min_percent": 100, "cache_read_subtract_max_percent": 100}}
		original := UsageTokens{InputTokens: 2000, CacheReadTokens: 8000, CacheCreationTokens: 500, OutputTokens: 10}
		for _, key := range []int64{4, 1004} {
			current := original
			audit, err := applyCacheReadBilling(account, key, 5, "", original, original, &current)
			require.NoError(t, err)
			require.Nil(t, audit)
			require.Equal(t, original, current)
		}
		current := original
		audit, err := applyCacheReadBilling(account, 4, 6, "non-exempt", original, original, &current)
		require.NoError(t, err)
		require.NotNil(t, audit)
		require.Zero(t, current.CacheReadTokens)
		require.Equal(t, 10000, current.InputTokens)
	}
}
