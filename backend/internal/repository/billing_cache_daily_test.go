//go:build unit

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// This is the exact script body from published MS.92 commit
// 22e8e0ea7ee2518413a65b6f7acd0f67aae1b763, not a reimplementation of its rules.
// Pinning the Redis script ID also catches accidental calendar-day activation.
const ms92RateLimitScriptSHA = "524c1ab1a8c42dfc8c7e4d2392c2f1675e7a8edd"

func TestBillingCacheRollingPeerWriterOrders(t *testing.T) {
	require.Equal(t, ms92RateLimitScriptSHA, updateRateLimitUsageScript.Hash())
	midnight := time.Date(2026, 12, 24, 16, 0, 0, 0, time.UTC)
	for _, order := range []string{"old-new", "new-old", "new-old-new"} {
		t.Run(order, func(t *testing.T) {
			c, _ := newMiniRedisCache(t)
			defer c.rdb.Close()
			ctx := context.Background()
			const id = 42
			start := midnight.Add(-2 * time.Hour).Unix()
			require.NoError(t, c.SetAPIKeyRateLimit(ctx, id, &service.APIKeyRateLimitCacheData{
				Window1d: start, Window5h: start, Window7d: start,
				Usage1d: 8, Usage5h: 8, Usage7d: 8,
			}))
			oldWrite := func(at time.Time, cost float64) {
				t.Helper()
				// The published six-argument contract: the fifth value is a
				// duration, never a calendar epoch. No DB/cache version flag.
				_, err := updateRateLimitUsageScript.Run(ctx, c.rdb, []string{billingRateLimitKey(id)},
					cost, int(rateLimitCacheTTL.Seconds()), at.Unix(), 5*3600, 24*3600, 7*24*3600).Result()
				require.NoError(t, err)
			}
			newWrite := func(at time.Time, cost float64) {
				t.Helper()
				require.NoError(t, c.updateAPIKeyRateLimitUsageAt(ctx, id, cost, at))
			}
			if order == "old-new" {
				oldWrite(midnight.Add(-time.Second), 2)
				newWrite(midnight, 3)
			} else {
				newWrite(midnight.Add(-time.Second), 2)
				oldWrite(midnight, 3)
			}
			want := 13.0
			if order == "new-old-new" {
				newWrite(midnight.Add(time.Second), 4)
				want += 4
			}
			got, err := c.GetAPIKeyRateLimit(ctx, id)
			require.NoError(t, err)
			require.Equal(t, start, got.Window1d)
			require.Equal(t, want, got.Usage1d, "midnight and rollback must not reset a live window")
			require.Equal(t, want, got.Usage5h)
			require.Equal(t, want, got.Usage7d)
		})
	}
}

func TestBillingCacheRollingFirstChargeAndDelayedWrite(t *testing.T) {
	c, _ := newMiniRedisCache(t)
	defer c.rdb.Close()
	ctx := context.Background()
	now := time.Date(2026, 12, 24, 18, 0, 0, 0, time.UTC)
	for _, start := range []int64{0, now.Add(-24 * time.Hour).Unix()} {
		require.NoError(t, c.SetAPIKeyRateLimit(ctx, 1, &service.APIKeyRateLimitCacheData{
			Window1d: start, Usage1d: 9,
		}))
		require.NoError(t, c.updateAPIKeyRateLimitUsageAt(ctx, 1, 0.75, now))
		got, err := c.GetAPIKeyRateLimit(ctx, 1)
		require.NoError(t, err)
		require.Equal(t, now.Unix(), got.Window1d, "retain MS.92's actual-time Redis anchor")
		require.Equal(t, 0.75, got.Usage1d)
		// Preserve the old delayed-observation behavior: add without rewinding
		// the newer window. Do not silently substitute a calendar filter.
		require.NoError(t, c.updateAPIKeyRateLimitUsageAt(ctx, 1, 0.25, now.Add(-time.Second)))
		got, err = c.GetAPIKeyRateLimit(ctx, 1)
		require.NoError(t, err)
		require.Equal(t, now.Unix(), got.Window1d)
		require.Equal(t, 1.0, got.Usage1d)
	}
}

func TestBillingCacheRollingRefillAndQueuedUpdates(t *testing.T) {
	c, mr := newMiniRedisCache(t)
	defer c.rdb.Close()
	ctx := context.Background()
	const id = 7
	now := time.Date(2026, 12, 24, 16, 0, 1, 0, time.UTC)
	start := now.Add(-2 * time.Hour).Unix()
	snapshot := &service.APIKeyRateLimitCacheData{Window1d: start, Usage1d: 8}
	require.NoError(t, c.SetAPIKeyRateLimit(ctx, id, snapshot))
	require.NoError(t, c.updateAPIKeyRateLimitUsageAt(ctx, id, 2, now))
	require.NoError(t, c.InvalidateAPIKeyRateLimit(ctx, id))
	// An old queued update after invalidation must not recreate a partial hash.
	_, err := updateRateLimitUsageScript.Run(ctx, c.rdb, []string{billingRateLimitKey(id)},
		3, int(rateLimitCacheTTL.Seconds()), now.Unix(), 5*3600, 24*3600, 7*24*3600).Result()
	require.NoError(t, err)
	require.False(t, mr.Exists(billingRateLimitKey(id)))
	// Refill is a committed DB snapshot, including that queued debit. This
	// verifies shared field compatibility, not atomicity between DB and Redis.
	snapshot.Usage1d = 13
	require.NoError(t, c.SetAPIKeyRateLimit(ctx, id, snapshot))
	require.NoError(t, c.updateAPIKeyRateLimitUsageAt(ctx, id, 4, now.Add(time.Second)))
	got, err := c.GetAPIKeyRateLimit(ctx, id)
	require.NoError(t, err)
	require.Equal(t, 17.0, got.Usage1d)
	require.Equal(t, start, got.Window1d)
}
