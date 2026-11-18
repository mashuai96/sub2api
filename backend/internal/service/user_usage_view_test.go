//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

type usageViewSettingsRepo struct {
	SettingRepository
	values  map[string]string
	readErr error
	writes  int
}

func (r *usageViewSettingsRepo) GetValue(_ context.Context, key string) (string, error) {
	if r.readErr != nil {
		return "", r.readErr
	}
	v, ok := r.values[key]
	if !ok {
		return "", ErrSettingNotFound
	}
	return v, nil
}
func (r *usageViewSettingsRepo) GetAll(context.Context) (map[string]string, error) {
	out := make(map[string]string, len(r.values))
	for k, v := range r.values {
		out[k] = v
	}
	return out, nil
}
func (r *usageViewSettingsRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := map[string]string{}
	for _, k := range keys {
		if v, ok := r.values[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}
func (r *usageViewSettingsRepo) SetMultiple(_ context.Context, values map[string]string) error {
	r.writes++
	for k, v := range values {
		r.values[k] = v
	}
	return nil
}

type usageViewUserRepo struct {
	UserRepository
	modes map[int64]string
	err   error
}

func (r *usageViewUserRepo) GetUsageView(_ context.Context, id int64) (string, error) {
	if r.err != nil {
		return "", r.err
	}
	if v, ok := r.modes[id]; ok {
		return v, nil
	}
	return UsageViewDefault, nil
}
func (*usageViewUserRepo) SetUsageView(context.Context, int64, string) error {
	panic("reads must not write preferences")
}

func TestUserUsageViewResolvesGlobalDefaultAndExplicitOverrides(t *testing.T) {
	ctx := context.Background()
	users := &usageViewUserRepo{modes: map[int64]string{2: UsageViewLegacy, 3: UsageViewLatest}}
	settings := &usageViewSettingsRepo{values: map[string]string{}}
	svc := NewUserService(users, settings, nil, nil)
	for _, storedDefault := range []string{"", UsageViewLegacy, UsageViewLatest, "invalid"} {
		t.Run("global_"+storedDefault, func(t *testing.T) {
			if storedDefault == "" {
				delete(settings.values, SettingKeyUsageViewDefault)
			} else {
				settings.values[SettingKeyUsageViewDefault] = storedDefault
			}
			wantDefault := UsageViewLegacy
			if storedDefault == UsageViewLatest {
				wantDefault = UsageViewLatest
			}
			for id, mode := range map[int64]string{1: UsageViewDefault, 2: UsageViewLegacy, 3: UsageViewLatest} {
				view, err := svc.GetUsageView(ctx, id)
				require.NoError(t, err)
				wantEffective := mode
				if mode == UsageViewDefault {
					wantEffective = wantDefault
				}
				require.Equal(t, &UserUsageView{Mode: mode, EffectiveMode: wantEffective, DefaultMode: wantDefault}, view)
			}
		})
	}
	require.Equal(t, map[int64]string{2: UsageViewLegacy, 3: UsageViewLatest}, users.modes)
	require.Zero(t, settings.writes)
}

func TestUserUsageViewDoesNotHideRepositoryFailures(t *testing.T) {
	ctx := context.Background()
	settings := &usageViewSettingsRepo{readErr: errors.New("settings unavailable")}
	users := &usageViewUserRepo{modes: map[int64]string{1: UsageViewLatest}}
	svc := NewUserService(users, settings, nil, nil)
	view, err := svc.GetUsageView(ctx, 1)
	require.Nil(t, view)
	require.ErrorIs(t, err, settings.readErr)
	users.err = ErrUserNotFound
	_, err = svc.GetUsageView(ctx, 1)
	require.ErrorIs(t, err, ErrUserNotFound)
}

func TestUsageViewDefaultSettingsValidationAndPersistence(t *testing.T) {
	ctx := context.Background()
	for _, mode := range []string{UsageViewLegacy, UsageViewLatest, "default", "invalid", "LATEST", " latest "} {
		t.Run(mode, func(t *testing.T) {
			repo := &usageViewSettingsRepo{values: map[string]string{SettingKeySiteName: "unchanged"}}
			svc := NewSettingService(repo, &config.Config{})
			settings, err := svc.GetAllSettings(ctx)
			require.NoError(t, err)
			settings.UsageViewDefault, settings.SiteName = mode, "changed"
			err = svc.UpdateSettings(ctx, settings)
			if mode != UsageViewLegacy && mode != UsageViewLatest {
				require.Equal(t, "INVALID_USAGE_VIEW_DEFAULT", infraerrors.Reason(err))
				require.Zero(t, repo.writes)
				require.Equal(t, "unchanged", repo.values[SettingKeySiteName])
				return
			}
			require.NoError(t, err)
			require.Equal(t, mode, repo.values[SettingKeyUsageViewDefault])
			reloaded, err := svc.GetAllSettings(ctx)
			require.NoError(t, err)
			require.Equal(t, mode, reloaded.UsageViewDefault)
			settings.UsageViewDefault = ""
			require.NoError(t, svc.UpdateSettings(ctx, settings))
			require.Equal(t, mode, repo.values[SettingKeyUsageViewDefault], "older internal callers must preserve this setting")
			settings.UsageViewDefault = UsageViewLegacy
			require.NoError(t, svc.UpdateSettingsOmitting(ctx, settings, OmittedSettingKeys{SettingKeyUsageViewDefault: {}}))
			require.Equal(t, mode, repo.values[SettingKeyUsageViewDefault], "the standard omission mask must preserve the setting")
			public, err := svc.GetPublicSettings(ctx)
			require.NoError(t, err)
			body, err := json.Marshal(public)
			require.NoError(t, err)
			require.NotContains(t, string(body), SettingKeyUsageViewDefault)
		})
	}
}
