package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type plazaVerificationRepo struct {
	SettingRepository
	raw string
	err error
}

func (r plazaVerificationRepo) GetValue(context.Context, string) (string, error) {
	return r.raw, r.err
}

func TestPlazaVideoVerificationRecords(t *testing.T) {
	now := time.Date(2026, 11, 10, 11, 45, 0, 0, time.UTC)
	valid := func() PlazaVideoVerificationRecord {
		return PlazaVideoVerificationRecord{GroupID: 62, Platform: "openai", Model: "video-test", Result: PlazaVideoVerification{
			Status: "passed", RecordedAt: now, TestedAt: &now, TaskID: "vidtask_evidence", Note: "1280x720 / 4s",
		}}
	}
	for _, status := range []string{"passed", "caveat", "failed", "untested"} {
		t.Run(status, func(t *testing.T) {
			r := valid()
			r.Result.Status = status
			if status == "untested" {
				r.Result.TestedAt = nil
				r.Result.TaskID = ""
			}
			b, err := json.Marshal([]PlazaVideoVerificationRecord{r})
			require.NoError(t, err)
			s := &SettingService{settingRepo: plazaVerificationRepo{raw: string(b)}}
			got, err := s.GetPlazaVideoVerifications(context.Background())
			require.NoError(t, err)
			require.Equal(t, []PlazaVideoVerificationRecord{r}, got)
		})
	}
	for _, tc := range []struct {
		name string
		edit func(*PlazaVideoVerificationRecord)
	}{
		{"missing group", func(r *PlazaVideoVerificationRecord) { r.GroupID = 0 }},
		{"unknown status", func(r *PlazaVideoVerificationRecord) { r.Result.Status = "available" }},
		{"missing date", func(r *PlazaVideoVerificationRecord) { r.Result.TestedAt = nil }},
		{"missing record time", func(r *PlazaVideoVerificationRecord) { r.Result.RecordedAt = time.Time{} }},
		{"invalid task", func(r *PlazaVideoVerificationRecord) { r.Result.TaskID = "https://invalid.example" }},
		{"untested with evidence", func(r *PlazaVideoVerificationRecord) { r.Result.Status = "untested" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := valid()
			tc.edit(&r)
			b, err := json.Marshal([]PlazaVideoVerificationRecord{r})
			require.NoError(t, err)
			s := &SettingService{settingRepo: plazaVerificationRepo{raw: string(b)}}
			got, err := s.GetPlazaVideoVerifications(context.Background())
			require.Error(t, err)
			require.Nil(t, got)
		})
	}
	b, err := json.Marshal([]PlazaVideoVerificationRecord{valid(), valid()})
	require.NoError(t, err)
	s := &SettingService{settingRepo: plazaVerificationRepo{raw: string(b)}}
	_, err = s.GetPlazaVideoVerifications(context.Background())
	require.Error(t, err)
	for _, raw := range []string{"", "  ", "[]", "null"} {
		s.settingRepo = plazaVerificationRepo{raw: raw}
		got, err := s.GetPlazaVideoVerifications(context.Background())
		require.NoError(t, err)
		require.Empty(t, got)
	}
	for _, raw := range []string{"{", `{ "status": "passed" }`} {
		s.settingRepo = plazaVerificationRepo{raw: raw}
		_, err := s.GetPlazaVideoVerifications(context.Background())
		require.Error(t, err)
	}
	s.settingRepo = plazaVerificationRepo{err: ErrSettingNotFound}
	got, err := s.GetPlazaVideoVerifications(context.Background())
	require.NoError(t, err)
	require.Empty(t, got)
	s.settingRepo = plazaVerificationRepo{err: errors.New("storage unavailable")}
	_, err = s.GetPlazaVideoVerifications(context.Background())
	require.Error(t, err)
}
