package service

import (
	"context"
	"errors"
)

const UsageViewDefault = "default"
const UsageViewLegacy = "legacy_2_19_4"
const UsageViewLatest = "latest"
const SettingKeyUsageViewDefault = "usage_view_default"

type UserUsageView struct {
	Mode          string `json:"mode"`
	EffectiveMode string `json:"effective_mode"`
	DefaultMode   string `json:"default_mode"`
}

func normalizedUsageViewDefault(mode string) string {
	if mode == UsageViewLatest {
		return UsageViewLatest
	}
	return UsageViewLegacy
}

// Kept separate from UserRepository so UI preferences do not enter gateway auth snapshots.
type UserUsageViewRepository interface {
	GetUsageView(context.Context, int64) (string, error)
	SetUsageView(context.Context, int64, string) error
}

func (s *UserService) GetUsageView(ctx context.Context, userID int64) (*UserUsageView, error) {
	repo, ok := s.userRepo.(UserUsageViewRepository)
	if !ok {
		return nil, ErrServiceUnavailable
	}
	mode, err := repo.GetUsageView(ctx, userID)
	if err != nil {
		return nil, err
	}
	defaultMode := UsageViewLegacy
	if s.settingRepo != nil {
		stored, err := s.settingRepo.GetValue(ctx, SettingKeyUsageViewDefault)
		if err != nil && !errors.Is(err, ErrSettingNotFound) {
			return nil, err
		}
		defaultMode = normalizedUsageViewDefault(stored)
	}
	effectiveMode := mode
	if mode == UsageViewDefault {
		effectiveMode = defaultMode
	}
	return &UserUsageView{Mode: mode, EffectiveMode: effectiveMode, DefaultMode: defaultMode}, nil
}
