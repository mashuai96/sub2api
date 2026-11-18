package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const ModelPlazaVideoVerificationSetting = "model_plaza_admin_video_verifications_v1"

// Curated historical evidence, separate from public descriptions and live routing.
type PlazaVideoVerification struct {
	Status     string     `json:"status"`
	RecordedAt time.Time  `json:"recorded_at"`
	TestedAt   *time.Time `json:"tested_at,omitempty"`
	TaskID     string     `json:"task_id,omitempty"`
	Note       string     `json:"note"`
}

type PlazaVideoVerificationRecord struct {
	GroupID  int64                  `json:"group_id"`
	Platform string                 `json:"platform"`
	Model    string                 `json:"model"`
	Result   PlazaVideoVerification `json:"result"`
}

func (s *SettingService) GetPlazaVideoVerifications(ctx context.Context) ([]PlazaVideoVerificationRecord, error) {
	if s == nil || s.settingRepo == nil {
		return nil, nil
	}
	raw, err := s.settingRepo.GetValue(ctx, ModelPlazaVideoVerificationSetting)
	if errors.Is(err, ErrSettingNotFound) || (err == nil && strings.TrimSpace(raw) == "") {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var records []PlazaVideoVerificationRecord
	if len(raw) > 512*1024 || json.Unmarshal([]byte(raw), &records) != nil || len(records) > 500 {
		return nil, fmt.Errorf("invalid model plaza verification records")
	}
	seen := make(map[string]bool, len(records))
	for _, r := range records {
		key := fmt.Sprintf("%d\n%s\n%s", r.GroupID, r.Platform, r.Model)
		if r.GroupID <= 0 || r.Platform == "" || strings.TrimSpace(r.Model) == "" || len(r.Model) > 256 || len(r.Result.Note) > 3000 || r.Result.RecordedAt.IsZero() || seen[key] {
			return nil, fmt.Errorf("invalid model plaza verification record")
		}
		seen[key] = true
		switch r.Result.Status {
		case "passed", "caveat", "failed":
			if r.Result.TestedAt == nil || r.Result.TestedAt.IsZero() || !videoContentTaskID.MatchString(r.Result.TaskID) {
				return nil, fmt.Errorf("model plaza verification requires dated task evidence")
			}
		case "untested":
			if r.Result.TestedAt != nil || r.Result.TaskID != "" {
				return nil, fmt.Errorf("untested model cannot claim task evidence")
			}
		default:
			return nil, fmt.Errorf("invalid model plaza verification status")
		}
	}
	return records, nil
}
