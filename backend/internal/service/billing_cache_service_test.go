package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type billingCacheWorkerStub struct {
	balanceUpdates      int64
	subscriptionUpdates int64
}

func (b *billingCacheWorkerStub) GetUserBalance(ctx context.Context, userID int64) (float64, error) {
	return 0, errors.New("not implemented")
}

func (b *billingCacheWorkerStub) SetUserBalance(ctx context.Context, userID int64, balance float64) error {
	atomic.AddInt64(&b.balanceUpdates, 1)
	return nil
}

func (b *billingCacheWorkerStub) DeductUserBalance(ctx context.Context, userID int64, amount float64) error {
	atomic.AddInt64(&b.balanceUpdates, 1)
	return nil
}

func (b *billingCacheWorkerStub) InvalidateUserBalance(ctx context.Context, userID int64) error {
	return nil
}

func (b *billingCacheWorkerStub) GetSubscriptionCache(ctx context.Context, userID, groupID int64) (*SubscriptionCacheData, error) {
	return nil, errors.New("not implemented")
}

func (b *billingCacheWorkerStub) SetSubscriptionCache(ctx context.Context, userID, groupID int64, data *SubscriptionCacheData) error {
	atomic.AddInt64(&b.subscriptionUpdates, 1)
	return nil
}

func (b *billingCacheWorkerStub) UpdateSubscriptionUsage(ctx context.Context, userID, groupID int64, cost float64) error {
	atomic.AddInt64(&b.subscriptionUpdates, 1)
	return nil
}

func (b *billingCacheWorkerStub) InvalidateSubscriptionCache(ctx context.Context, userID, groupID int64) error {
	return nil
}

func (b *billingCacheWorkerStub) GetAPIKeyRateLimit(ctx context.Context, keyID int64) (*APIKeyRateLimitCacheData, error) {
	return nil, errors.New("not implemented")
}

func (b *billingCacheWorkerStub) SetAPIKeyRateLimit(ctx context.Context, keyID int64, data *APIKeyRateLimitCacheData) error {
	return nil
}

func (b *billingCacheWorkerStub) UpdateAPIKeyRateLimitUsage(ctx context.Context, keyID int64, cost float64) error {
	return nil
}

func (b *billingCacheWorkerStub) InvalidateAPIKeyRateLimit(ctx context.Context, keyID int64) error {
	return nil
}

func (b *billingCacheWorkerStub) GetUserPlatformQuotaCache(ctx context.Context, userID int64, platform string) (*UserPlatformQuotaCacheEntry, bool, error) {
	return nil, false, nil
}

func (b *billingCacheWorkerStub) SetUserPlatformQuotaCache(ctx context.Context, userID int64, platform string, entry *UserPlatformQuotaCacheEntry, ttl time.Duration) error {
	return nil
}

func (b *billingCacheWorkerStub) DeleteUserPlatformQuotaCache(ctx context.Context, userID int64, platform string) error {
	return nil
}

func (b *billingCacheWorkerStub) IncrUserPlatformQuotaUsageCache(ctx context.Context, userID int64, platform string, cost float64, ttl time.Duration, markDirty bool) error {
	return nil
}

func (b *billingCacheWorkerStub) PopDirtyUserPlatformQuotaKeys(ctx context.Context, n int) ([]UserPlatformQuotaKey, error) {
	return nil, nil
}

func (b *billingCacheWorkerStub) ReaddDirtyUserPlatformQuotaKeys(ctx context.Context, keys []UserPlatformQuotaKey) error {
	return nil
}

func (b *billingCacheWorkerStub) BatchGetUserPlatformQuotaCache(ctx context.Context, keys []UserPlatformQuotaKey) ([]*UserPlatformQuotaCacheEntry, error) {
	return nil, nil
}

func TestBillingCacheServiceQueueHighLoad(t *testing.T) {
	cache := &billingCacheWorkerStub{}
	svc := NewBillingCacheService(cache, nil, nil, nil, nil, nil, &config.Config{}, nil)
	t.Cleanup(svc.Stop)

	start := time.Now()
	for i := 0; i < cacheWriteBufferSize*2; i++ {
		svc.QueueDeductBalance(1, 1)
	}
	require.Less(t, time.Since(start), 2*time.Second)

	svc.QueueUpdateSubscriptionUsage(1, 2, 1.5)

	require.Eventually(t, func() bool {
		return atomic.LoadInt64(&cache.balanceUpdates) > 0
	}, 2*time.Second, 10*time.Millisecond)

	require.Eventually(t, func() bool {
		return atomic.LoadInt64(&cache.subscriptionUpdates) > 0
	}, 2*time.Second, 10*time.Millisecond)
}

func TestBillingCacheServiceEnqueueAfterStopReturnsFalse(t *testing.T) {
	cache := &billingCacheWorkerStub{}
	svc := NewBillingCacheService(cache, nil, nil, nil, nil, nil, &config.Config{}, nil)
	svc.Stop()

	enqueued := svc.enqueueCacheWrite(cacheWriteTask{
		kind:   cacheWriteDeductBalance,
		userID: 1,
		amount: 1,
	})
	require.False(t, enqueued)
}

// Models the published SQL and Redis window contracts at the service boundary.
// Actual SQL/Lua bodies are covered by the repository rolling-compatibility tests;
// this regression covers admission and queued settlement, which writer-only tests
// cannot check. Direct settlement finalization queues updates; staged receipt
// delivery and simple-mode finalization invalidate Redis separately and are not
// the queued-update path exercised here.
type ms92AdmissionStore struct {
	BillingCache
	mu            sync.Mutex
	db            APIKeyRateLimitData
	cached        *APIKeyRateLimitCacheData
	resets        int
	invalidations int
}

func ms92AdmissionDayStart(now time.Time) time.Time {
	local := now.In(time.FixedZone("DB Asia/Shanghai", 8*60*60))
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
}

func (s *ms92AdmissionStore) GetRateLimitData(context.Context, int64) (*APIKeyRateLimitData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data := s.db
	return &data, nil
}

// A nil cost models ResetRateLimitWindows; a positive cost models the published
// SQL debit. Do not replace its day-truncated daily/weekly SQL anchor with the
// Redis writer's actual-time anchor.
func (s *ms92AdmissionStore) applySQL(cost *float64) {
	now := time.Now()
	for _, w := range []struct {
		usage  *float64
		start  **time.Time
		period time.Duration
	}{
		{&s.db.Usage5h, &s.db.Window5hStart, RateLimitWindow5h},
		{&s.db.Usage1d, &s.db.Window1dStart, RateLimitWindow1d},
		{&s.db.Usage7d, &s.db.Window7dStart, RateLimitWindow7d},
	} {
		expired := *w.start != nil && !now.Before((*w.start).Add(w.period))
		if cost == nil {
			if !expired {
				continue
			}
			*w.usage = 0
		} else if expired {
			*w.usage = *cost
		} else {
			*w.usage += *cost
		}
		if expired || *w.start == nil {
			anchor := now
			if w.period != RateLimitWindow5h {
				anchor = ms92AdmissionDayStart(now)
			}
			*w.start = &anchor
		}
	}
}

func (s *ms92AdmissionStore) ResetRateLimitWindows(context.Context, int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resets++
	s.applySQL(nil)
	return nil
}

func (s *ms92AdmissionStore) settle(cost float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.applySQL(&cost)
}

func (s *ms92AdmissionStore) GetAPIKeyRateLimit(context.Context, int64) (*APIKeyRateLimitCacheData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cached == nil {
		return nil, errors.New("cache miss")
	}
	data := *s.cached
	return &data, nil
}

func (s *ms92AdmissionStore) SetAPIKeyRateLimit(_ context.Context, _ int64, data *APIKeyRateLimitCacheData) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	copy := *data
	s.cached = &copy
	return nil
}

func (s *ms92AdmissionStore) InvalidateAPIKeyRateLimit(context.Context, int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.invalidations++
	s.cached = nil
	return nil
}

func (s *ms92AdmissionStore) UpdateAPIKeyRateLimitUsage(_ context.Context, _ int64, cost float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cached == nil {
		return nil // The published Lua script must not recreate a missing hash.
	}
	now := time.Now().Unix()
	for _, w := range []struct {
		usage  *float64
		start  *int64
		period time.Duration
	}{
		{&s.cached.Usage5h, &s.cached.Window5h, RateLimitWindow5h},
		{&s.cached.Usage1d, &s.cached.Window1d, RateLimitWindow1d},
		{&s.cached.Usage7d, &s.cached.Window7d, RateLimitWindow7d},
	} {
		if *w.start == 0 || now-*w.start >= int64(w.period/time.Second) {
			*w.usage, *w.start = cost, now
		} else {
			*w.usage += cost
		}
	}
	return nil
}

func TestDailyAdmissionQueuedSettlementAndMS92ReaderRollover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		// Use 06:00 rather than midnight so losing admission invalidation would
		// leave a visible six-hour SQL/Redis daily-anchor disagreement.
		first := ms92AdmissionDayStart(time.Now()).Add(30 * time.Hour)
		time.Sleep(time.Until(first))
		day := ms92AdmissionDayStart(time.Now())
		start5h, start1d, start7d := first.Add(-time.Hour), day.Add(-24*time.Hour), first.Add(-48*time.Hour)
		store := &ms92AdmissionStore{
			db: APIKeyRateLimitData{
				Usage5h: 2, Usage1d: 8, Usage7d: 4,
				Window5hStart: &start5h, Window1dStart: &start1d, Window7dStart: &start7d,
			},
			cached: &APIKeyRateLimitCacheData{
				Usage5h: 2, Usage1d: 8, Usage7d: 4,
				Window5h: start5h.Unix(), Window1d: start1d.Unix(), Window7d: start7d.Unix(),
			},
		}
		svc := &BillingCacheService{cache: store, apiKeyRateLimitLoader: store}
		svc.startCacheWriteWorkers()
		defer svc.Stop()
		oldReader := &BillingCacheService{cache: store, apiKeyRateLimitLoader: store}
		key := &APIKey{ID: 42, RateLimit5h: 100, RateLimit1d: 10, RateLimit7d: 100}
		oldRead := func() error {
			// This is the unchanged published MS.92 normal-mode admission path.
			return oldReader.checkAPIKeyRateLimitsWithPending(ctx, key, 0)
		}
		charge := func(cost float64) {
			store.settle(cost)
			// Exercise the actual direct-settlement finalizer, which queues the
			// rate delta. Staged receipt delivery independently invalidates it.
			finalizePostUsageBilling(ctx, &postUsageBillingParams{
				APIKey: key, Account: &Account{ID: 7}, Cost: &CostBreakdown{ActualCost: cost},
			}, &billingDeps{billingCacheService: svc, deferredService: &DeferredService{}}, nil)
			synctest.Wait()
		}

		require.NoError(t, svc.checkAPIKeyRateLimits(ctx, key))
		synctest.Wait() // Select the published reset-before-settlement interleaving.
		require.Equal(t, 1, store.resets, "daily-only DB admission skipped the published expiry reset")
		require.Equal(t, 1, store.invalidations)
		require.Nil(t, store.cached)
		require.True(t, store.db.Window1dStart.Equal(day))
		require.Equal(t, 2.0, store.db.Usage5h)
		require.Equal(t, 4.0, store.db.Usage7d)
		charge(3)
		require.Nil(t, store.cached, "a delayed queued update cannot create a partial cache entry")
		require.NoError(t, oldRead())
		require.Equal(t, day.Unix(), store.cached.Window1d)
		require.Equal(t, 3.0, store.cached.Usage1d)
		require.Equal(t, 5.0, store.cached.Usage5h)
		require.Equal(t, 7.0, store.cached.Usage7d)

		// A later accepted request refreshes 5h while 1d/7d remain active. Thus
		// neither other window can accidentally mask a daily-only rollover bug.
		time.Sleep(17 * time.Hour)
		require.NoError(t, svc.checkAPIKeyRateLimits(ctx, key))
		synctest.Wait()
		require.Equal(t, 2, store.resets)
		charge(7)
		require.ErrorIs(t, oldRead(), ErrAPIKeyRateLimit1dExceeded)
		require.Equal(t, day.Add(23*time.Hour).Unix(), store.cached.Window5h)
		require.Equal(t, day.Unix(), store.cached.Window1d)
		require.Equal(t, start7d.Unix(), store.cached.Window7d)
		require.Equal(t, 10.0, store.cached.Usage1d)

		time.Sleep(time.Hour)
		require.NoError(t, svc.checkAPIKeyRateLimits(ctx, key))
		synctest.Wait()
		require.Equal(t, 3, store.resets)
		require.Equal(t, 3, store.invalidations)
		require.NoError(t, oldRead(), "the MS.92 cache reader must not reject until 06:00 after SQL has rolled over")
		require.Equal(t, day.Add(24*time.Hour).Unix(), store.cached.Window1d)
		require.Zero(t, store.cached.Usage1d)
		require.Equal(t, 7.0, store.cached.Usage5h)
		require.Equal(t, 14.0, store.cached.Usage7d)
		require.Equal(t, day.Add(23*time.Hour).Unix(), store.cached.Window5h)
		require.Equal(t, start7d.Unix(), store.cached.Window7d)
	})
}
