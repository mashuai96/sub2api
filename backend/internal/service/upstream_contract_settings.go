package service

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/Wei-Shaw/sub2api/internal/upstreamcontract"
)

func (s *SettingService) ConfigureUpstreamContract(db *sql.DB) {
	s.UpstreamContract = upstreamcontract.New(s.settingRepo, db)
}

func (s *SettingService) ValidateUpstreamContractGroups(ctx context.Context, value upstreamcontract.Settings) error {
	if err := value.Validate(); err != nil {
		return err
	}
	// An obsolete group must not prevent disabling the feature or switching
	// to all groups, where the saved selection is not consulted.
	if !value.Enabled || value.Scope == "all" {
		return nil
	}
	for _, id := range value.GroupIDs {
		if s.defaultSubGroupReader == nil {
			return fmt.Errorf("group lookup unavailable")
		}
		group, err := s.defaultSubGroupReader.GetByID(ctx, id)
		if err != nil || group == nil {
			return fmt.Errorf("group %d is unavailable; refresh the group list", id)
		}
	}
	return nil
}
