package service

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
)

const PlaygroundDefaultModel = "gpt-6-astra"
const PlaygroundMinimumGroupRate = 0.15

// The concrete PostgreSQL repository supplies a transaction-scoped owner lock.
// Keep this optional interface out of the general repository/mocking contract.
type playgroundKeyLocker interface {
	WithPlaygroundKeyLock(context.Context, int64, func(context.Context) error) error
}

// EnsurePlaygroundDefault creates at most one initial key across tabs/instances.
// Existing keys, their groups, permissions, quotas and billing are never edited.
func (s *APIKeyService) EnsurePlaygroundDefault(ctx context.Context, userID int64) (*APIKey, error) {
	locker, ok := s.apiKeyRepo.(playgroundKeyLocker)
	if !ok || userID <= 0 {
		return nil, infraerrors.ServiceUnavailable("PLAYGROUND_KEY_UNAVAILABLE", "default key creation is unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var result *APIKey
	err := locker.WithPlaygroundKeyLock(ctx, userID, func(ctx context.Context) error {
		keys, page, err := s.apiKeyRepo.ListByUserID(ctx, userID, pagination.PaginationParams{Page: 1, PageSize: 100, SortBy: "id", SortOrder: "asc"}, APIKeyListFilters{})
		if err != nil {
			return err
		}
		if len(keys) > 0 || (page != nil && page.Total > 0) {
			for i := range keys {
				if keys[i].Status == StatusActive && s.CheckAPIKeyQuotaAndExpiry(&keys[i]) == nil {
					result = &keys[i]
					return nil
				}
			}
			return infraerrors.Conflict("PLAYGROUND_EXISTING_KEYS", "existing keys are present; choose or manage an existing key")
		}
		groups, err := s.GetAvailableGroups(ctx, userID)
		if err != nil {
			return err
		}
		rates, err := s.GetUserGroupRates(ctx, userID)
		if err != nil {
			return err
		}
		eligible := playgroundEligibleGroups(groups, rates)
		denied, err := s.GetUserGroupDeniedModels(ctx, userID)
		if err != nil {
			return err
		}
		allowed := eligible[:0]
		for _, group := range eligible {
			blocked := false
			for _, model := range denied[group.ID] {
				if strings.EqualFold(strings.TrimSpace(model), PlaygroundDefaultModel) {
					blocked = true
					break
				}
			}
			if !blocked {
				allowed = append(allowed, group)
			}
		}
		eligible = allowed
		if len(eligible) == 0 {
			return infraerrors.Forbidden("PLAYGROUND_NO_ELIGIBLE_GROUP", "no authorized OpenAI group with rate >= 0.15 supports the default playground model")
		}
		id := eligible[0].ID
		result, err = s.Create(ctx, userID, CreateAPIKeyRequest{Name: "网页体验台", GroupID: &id})
		if err == nil {
			result.Group = &eligible[0]
		}
		return err
	})
	return result, err
}

func playgroundEligibleGroups(groups []Group, rates map[int64]float64) []Group {
	eligible := make([]Group, 0)
	effective := func(g Group) float64 {
		if rate, ok := rates[g.ID]; ok {
			return rate
		}
		return g.RateMultiplier
	}
	for _, group := range groups {
		rate := effective(group)
		if group.Status != StatusActive || group.Platform != PlatformOpenAI || group.CodexCLIOnly || group.ClaudeCodeOnly ||
			!group.ModelAllowlist.Allows(PlaygroundDefaultModel) ||
			math.IsNaN(rate) || math.IsInf(rate, 0) || rate < PlaygroundMinimumGroupRate ||
			math.IsNaN(group.RateMultiplier) || math.IsInf(group.RateMultiplier, 0) || group.RateMultiplier < PlaygroundMinimumGroupRate {
			continue
		}
		eligible = append(eligible, group)
	}
	sort.Slice(eligible, func(i, j int) bool {
		if effective(eligible[i]) == effective(eligible[j]) {
			return eligible[i].ID < eligible[j].ID
		}
		return effective(eligible[i]) < effective(eligible[j])
	})
	return eligible
}
