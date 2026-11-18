package service

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVideoParameterErrorListsResolutionAndDurationLimits(t *testing.T) {
	capability := VideoCapability{Resolutions: []string{"720p"}, MinDurationSec: 8, MaxDurationSec: 8, DefaultDurationSec: 8}
	for _, tt := range []struct {
		name, resolution, param string
		seconds                 int
		want                    any
	}{
		{"resolution", "1080p", "resolution", 8, []string{"720p"}},
		{"too short", "720p", "seconds", 5, map[string]any{"min": 8, "max": 8, "unit": "seconds"}},
		{"too long", "720p", "seconds", 9, map[string]any{"min": 8, "max": 8, "unit": "seconds"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateVideoRequest(capability, VideoRequest{Model: "veo-3.1", Prompt: "test", Resolution: tt.resolution, DurationSec: tt.seconds})
			var detail *VideoParameterError
			require.ErrorAs(t, err, &detail)
			require.Equal(t, "veo-3.1", detail.Model)
			require.Equal(t, tt.param, detail.Param)
			require.Equal(t, tt.want, detail.Allowed)
			require.Equal(t, "configured_model_capabilities", detail.Source)
			if tt.param == "resolution" {
				require.True(t, errors.Is(err, ErrVideoResolutionUnsupported))
			}
		})
	}
}

func TestVideoParameterErrorReportsModelProfileRestrictions(t *testing.T) {
	profile := VideoModelCapability{Model: "video", MinDuration: 1, MaxDuration: 15, DefaultDuration: 5,
		Durations: []int{5, 10}, Resolutions: []string{"720p"}, Fields: []string{"image", "aspect_ratio"},
		MinReferenceImages: 1, MaxReferenceImages: 1, Modes: []string{"image2video"}, AspectRatios: []string{"16:9"}}
	account := &Account{Credentials: map[string]any{"video_model_capabilities": []VideoModelCapability{profile}}}
	base := VideoRequest{Model: "video", Prompt: "test", DurationSec: 5, Resolution: "720p", ImageURL: "https://example.com/reference.png", Mode: "image2video", AspectRatio: "16:9"}
	for _, tt := range []struct {
		name, param string
		change      func(*VideoRequest)
	}{
		{"duration", "seconds", func(r *VideoRequest) { r.DurationSec = 6 }},
		{"missing image", "input_reference / images", func(r *VideoRequest) { r.ImageURL = "" }},
		{"image count", "input_reference / images", func(r *VideoRequest) { r.ReferenceURLs = []string{"https://example.com/second.png"} }},
		{"mode", "mode", func(r *VideoRequest) { r.Mode = "reference" }},
		{"aspect", "aspect_ratio", func(r *VideoRequest) { r.AspectRatio = "1:1" }},
		{"watermark", "watermark", func(r *VideoRequest) { no := false; r.Watermark = &no }},
		{"both options", "fields", func(r *VideoRequest) { no := false; r.Watermark = &no; r.GenerateAudio = &no }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := base
			tt.change(&r)
			_, err := resolveVideoCapability(account, NewOpenAIVideoProvider(), r)
			var detail *VideoParameterError
			require.ErrorAs(t, err, &detail)
			require.Equal(t, tt.param, detail.Param)
			require.NotNil(t, detail.Allowed)
			require.Contains(t, detail.Message, "video")
		})
	}
}
