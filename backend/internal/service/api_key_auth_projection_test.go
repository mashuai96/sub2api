package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type projectedAuthRepo struct {
	APIKeyRepository
	value *APIKeyAuthProjection
	err   error
	reads int
}

func (r *projectedAuthRepo) GetByKeyForAuthProjection(context.Context, string) (*APIKeyAuthProjection, error) {
	r.reads++
	return r.value, r.err
}

type rejectingProjectionPolicy struct {
	UserGroupRateRepository
	reads int
}

func (r *rejectingProjectionPolicy) GetDeniedModelsByUserAndGroup(context.Context, int64, int64) ([]string, error) {
	r.reads++
	return nil, errors.New("separate read must not happen")
}
func (r *rejectingProjectionPolicy) GetRPMOverrideByUserAndGroup(context.Context, int64, int64) (*int, error) {
	r.reads++
	return nil, errors.New("separate read must not happen")
}

func TestAuthPolicyProjectedReadIsSingleUse(t *testing.T) {
	gid := int64(9)
	rpm := 0
	repo := &projectedAuthRepo{value: &APIKeyAuthProjection{GroupPolicyRead: true, Key: &APIKey{ID: 7, UserID: 8, GroupID: &gid, Status: StatusActive,
		User: &User{ID: 8, Status: StatusActive, UserGroupDeniedModels: []string{"blocked"}, UserGroupRPMOverride: &rpm, UserGroupRPMOverrideGroupID: gid}}}}
	policies := &rejectingProjectionPolicy{}
	s := &APIKeyService{apiKeyRepo: repo, userGroupRateRepo: policies}
	entry, err := s.loadAuthCacheEntry(context.Background(), "synthetic-key", "cache")
	require.NoError(t, err)
	require.Equal(t, 1, repo.reads)
	require.Zero(t, policies.reads)
	require.Equal(t, []string{"blocked"}, entry.Snapshot.User.UserGroupDeniedModels)
	require.NotNil(t, entry.Snapshot.User.UserGroupRPMOverride)
	require.Zero(t, *entry.Snapshot.User.UserGroupRPMOverride)
	got, err := s.GetByKeyUncached(context.Background(), "synthetic-key")
	require.NoError(t, err)
	require.Equal(t, 2, repo.reads)
	require.Equal(t, []string{"blocked"}, got.User.UserGroupDeniedModels)
	repo.err = errors.New("unavailable")
	got, err = s.GetByKeyUncached(context.Background(), "synthetic-key")
	require.Error(t, err)
	require.Nil(t, got)
	require.Equal(t, 3, repo.reads)
}

func TestAuthPolicyMissingOwnerIsNotUnknownKey(t *testing.T) {
	repo := &projectedAuthRepo{value: &APIKeyAuthProjection{GroupPolicyRead: true, Key: &APIKey{ID: 7, UserID: 8, Status: StatusActive}}}
	s := &APIKeyService{apiKeyRepo: repo}
	entry, err := s.loadAuthCacheEntry(context.Background(), "synthetic-key", "cache")
	require.ErrorIs(t, err, ErrUserNotFound)
	require.NotErrorIs(t, err, ErrAPIKeyNotFound)
	require.Nil(t, entry)
}
