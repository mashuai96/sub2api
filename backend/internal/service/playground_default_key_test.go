//go:build unit

package service

import (
	"context"
	"math"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/stretchr/testify/require"
)

type playgroundKeyRepo struct {
	APIKeyRepository
	mu   sync.Mutex
	keys []APIKey
}

func (r *playgroundKeyRepo) WithPlaygroundKeyLock(ctx context.Context, _ int64, fn func(context.Context) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return fn(ctx)
}
func (r *playgroundKeyRepo) ListByUserID(context.Context, int64, pagination.PaginationParams, APIKeyListFilters) ([]APIKey, *pagination.PaginationResult, error) {
	return append([]APIKey(nil), r.keys...), &pagination.PaginationResult{Total: int64(len(r.keys))}, nil
}
func (r *playgroundKeyRepo) Create(_ context.Context, k *APIKey) error {
	k.ID = int64(len(r.keys) + 1)
	r.keys = append(r.keys, *k)
	return nil
}

type playgroundUsers struct{ UserRepository }

func (playgroundUsers) GetByID(_ context.Context, id int64) (*User, error) {
	return &User{ID: id, Status: StatusActive}, nil
}

type playgroundGroups struct {
	GroupRepository
	groups []Group
}

func (r playgroundGroups) ListActive(context.Context) ([]Group, error) { return r.groups, nil }
func (r playgroundGroups) GetByID(_ context.Context, id int64) (*Group, error) {
	for _, g := range r.groups {
		if g.ID == id {
			return &g, nil
		}
	}
	return nil, ErrGroupNotFound
}

type playgroundSubscriptions struct{ UserSubscriptionRepository }

func (playgroundSubscriptions) ListActiveByUserID(context.Context, int64) ([]UserSubscription, error) {
	return nil, nil
}

type playgroundRates struct {
	UserGroupRateRepository
	rates map[int64]float64
}

func (r playgroundRates) GetByUserID(context.Context, int64) (map[int64]float64, error) {
	return r.rates, nil
}
func (r playgroundRates) GetDeniedModelsByUserID(context.Context, int64) (map[int64][]string, error) {
	return nil, nil
}

func TestPlaygroundEligibleGroupsRespectRatePolicy(t *testing.T) {
	group := func(id int64, rate float64) Group {
		return Group{ID: id, Status: StatusActive, Platform: PlatformOpenAI, RateMultiplier: rate}
	}
	groups := []Group{group(1, .13), group(2, .15), group(3, .2), group(4, .1), group(5, math.NaN()), group(6, .2), group(7, .2), group(8, .2)}
	groups[5].CodexCLIOnly = true
	groups[6].ModelAllowlist = GroupModelAllowlist{Enabled: true, Models: []string{"other"}}
	groups[7].Platform = PlatformAnthropic
	got := playgroundEligibleGroups(groups, map[int64]float64{3: .14, 4: .3})
	require.Len(t, got, 1)
	require.Equal(t, int64(2), got[0].ID)
}

func TestPlaygroundDefaultConcurrentRequestsCreateOnce(t *testing.T) {
	repo := &playgroundKeyRepo{}
	groups := playgroundGroups{groups: []Group{{ID: 1, Status: StatusActive, Platform: PlatformOpenAI, RateMultiplier: .13}, {ID: 2, Status: StatusActive, Platform: PlatformOpenAI, RateMultiplier: .15}, {ID: 3, Status: StatusActive, Platform: PlatformOpenAI, RateMultiplier: .4}}}
	s := NewAPIKeyService(repo, playgroundUsers{}, groups, playgroundSubscriptions{}, playgroundRates{}, nil, &config.Config{})
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			key, err := s.EnsurePlaygroundDefault(context.Background(), 77)
			require.NoError(t, err)
			require.Equal(t, int64(1), key.ID)
			require.Equal(t, int64(2), *key.GroupID)
		}()
	}
	wg.Wait()
	require.Len(t, repo.keys, 1)
	require.Equal(t, "网页体验台", repo.keys[0].Name)
	require.Zero(t, repo.keys[0].Quota)
	require.Zero(t, repo.keys[0].QuotaUsed)
}

func TestPlaygroundDefaultNeverReplacesExistingInactiveKey(t *testing.T) {
	repo := &playgroundKeyRepo{keys: []APIKey{{ID: 9, UserID: 77, Status: "inactive", Key: "existing", Name: "untouched"}}}
	s := NewAPIKeyService(repo, playgroundUsers{}, playgroundGroups{}, playgroundSubscriptions{}, playgroundRates{}, nil, &config.Config{})
	_, err := s.EnsurePlaygroundDefault(context.Background(), 77)
	require.Error(t, err)
	require.Len(t, repo.keys, 1)
	require.Equal(t, "untouched", repo.keys[0].Name)
}

func TestPlaygroundDefaultNoEligibleGroupCreatesNothing(t *testing.T) {
	repo := &playgroundKeyRepo{}
	s := NewAPIKeyService(repo, playgroundUsers{}, playgroundGroups{groups: []Group{{ID: 1, Status: StatusActive, Platform: PlatformOpenAI, RateMultiplier: .13}}}, playgroundSubscriptions{}, playgroundRates{}, nil, &config.Config{})
	_, err := s.EnsurePlaygroundDefault(context.Background(), 77)
	require.Error(t, err)
	require.Empty(t, repo.keys)
}
