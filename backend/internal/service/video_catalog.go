package service

import (
	"context"
	"encoding/json"
	"errors"
)

// Public capabilities are a whitelist, not serialized supplier profiles.
type PublicVideoCapability struct {
	AudioRequiresVisual bool     `json:"audio_requires_visual"`
	Family              string   `json:"family,omitempty"`
	Description         string   `json:"description,omitempty"`
	Notes               string   `json:"notes,omitempty"`
	MinDuration         int      `json:"min_duration"`
	MaxDuration         int      `json:"max_duration"`
	DefaultDuration     int      `json:"default_duration"`
	Durations           []int    `json:"durations"`
	Resolutions         []string `json:"resolutions"`
	DefaultResolution   string   `json:"default_resolution"`
	Fields              []string `json:"fields"`
	Modes               []string `json:"modes"`
	AspectRatios        []string `json:"aspect_ratios"`
	MinImages           int      `json:"min_reference_images"`
	MaxImages           int      `json:"max_reference_images"`
	ReferenceMinImages  int      `json:"reference_mode_min_images"`
	MaxVideos           int      `json:"max_reference_videos"`
	MaxAudio            int      `json:"max_reference_audio"`
}

func (s *ModelPlazaService) VideoCapabilities(ctx context.Context, groupID int64, models []string) (map[string][]PublicVideoCapability, error) {
	out := map[string][]PublicVideoCapability{}
	if s.gatewayService == nil || s.gatewayService.accountRepo == nil {
		return out, nil
	}
	accounts, err := s.gatewayService.accountRepo.ListByGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	resolved := make([]*Account, 0, len(accounts))
	for i := range accounts {
		a := &accounts[i]
		if a.Status != StatusActive || a.VideoProtocol() == "" {
			continue
		}
		if a.GetCredential("video_adaptation_source_id") != "" {
			a, err = s.gatewayService.settingService.ApplyVideoAdaptation(ctx, a)
			if err != nil {
				continue
			}
		}
		resolved = append(resolved, a)
	}
	for _, model := range models {
		seen := map[string]bool{}
		for _, a := range resolved {
			if !a.IsModelSupportedInGroup(&groupID, model) {
				continue
			}
			profile, err := matchingVideoProfile(a, model)
			if err != nil {
				return nil, err
			}
			if profile.Model == "" || profile.Disabled {
				continue
			}
			provider, ok := videoProviderForAccount(a, a.VideoProtocol())
			if !ok {
				continue
			}
			cap := provider.Capability()
			if profile.MinDuration > 0 {
				cap.MinDurationSec = profile.MinDuration
			}
			if profile.MaxDuration > 0 {
				cap.MaxDurationSec = profile.MaxDuration
			}
			if profile.DefaultDuration > 0 {
				cap.DefaultDurationSec = profile.DefaultDuration
			}
			if len(profile.Resolutions) > 0 {
				cap.Resolutions = profile.Resolutions
			}
			v := PublicVideoCapability{Family: profile.Family, Description: profile.Description, Notes: profile.Notes, MinDuration: cap.MinDurationSec, MaxDuration: cap.MaxDurationSec, DefaultDuration: cap.DefaultDurationSec, Durations: profile.Durations, Resolutions: cap.Resolutions, DefaultResolution: profile.DefaultResolution, Fields: profile.Fields, Modes: profile.Modes, AspectRatios: profile.AspectRatios, MinImages: profile.MinReferenceImages, MaxImages: profile.MaxReferenceImages, ReferenceMinImages: profile.ReferenceModeMinImages, MaxVideos: profile.MaxReferenceVideos, MaxAudio: profile.MaxReferenceAudio}
			v.AudioRequiresVisual = profile.AudioRequiresVisual
			b, _ := json.Marshal(v)
			if !seen[string(b)] {
				out[model] = append(out[model], v)
				seen[string(b)] = true
			}
		}
	}
	return out, nil
}

type VideoPortalSettings struct {
	DocsEnabled      bool `json:"docs_enabled"`
	StatusEnabled    bool `json:"status_enabled"`
	PlazaLinkEnabled bool `json:"plaza_link_enabled"`
}

const videoPortalSetting = "video_portal_navigation_v1"

func (s *SettingService) GetVideoPortal(ctx context.Context) (VideoPortalSettings, error) {
	v := VideoPortalSettings{true, true, true}
	if s == nil || s.settingRepo == nil {
		return v, nil
	}
	raw, err := s.settingRepo.GetValue(ctx, videoPortalSetting)
	if errors.Is(err, ErrSettingNotFound) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	if raw != "" {
		err = json.Unmarshal([]byte(raw), &v)
	}
	return v, err
}

func (s *SettingService) SaveVideoPortal(ctx context.Context, v VideoPortalSettings) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.settingRepo.Set(ctx, videoPortalSetting, string(b))
}
