package handler

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestVideoParameterErrorClientResponse(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/v1/videos", nil)
	cause := &service.VideoParameterError{Model: "veo-3.1", Param: "resolution", Received: "1080p", Allowed: []string{"720p"}, Source: "configured_model_capabilities", Message: "supported resolutions: 720p"}
	videoTaskError(c, infraerrors.New(400, "INVALID_VIDEO_REQUEST", cause.Error()).WithCause(cause))
	require.Equal(t, 400, w.Code)
	var body struct {
		Error map[string]any `json:"error"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, "INVALID_VIDEO_REQUEST", body.Error["code"])
	require.Equal(t, "veo-3.1", body.Error["model"])
	require.Equal(t, "resolution", body.Error["param"])
	require.Equal(t, "1080p", body.Error["received"])
	require.Equal(t, []any{"720p"}, body.Error["allowed"])
	require.Equal(t, "configured_model_capabilities", body.Error["source"])
}

func TestVideoCompatCamelCaseAliasesBothTransports(t *testing.T) {
	got, err := parseVideoCompatBoth(t, map[string]any{
		"model": "video", "prompt": "test", "durationSeconds": "5", "resolutionName": "720p", "size": "1280x720",
		"aspectRatio": "16:9", "generateAudio": true, "watermark": false, "negativePrompt": "blur", "mode": "frames",
	})
	require.NoError(t, err)
	require.Equal(t, 5, got.DurationSec)
	require.Equal(t, "720p", got.Resolution)
	require.Equal(t, "16:9", got.AspectRatio)
	require.Equal(t, "blur", got.NegativePrompt)
	require.True(t, *got.GenerateAudio)
	require.False(t, *got.Watermark)
	require.Equal(t, "text2video", got.Mode)
	for _, fields := range []map[string]any{
		{"aspectRatio": "16:9", "ratio": "9:16"},
		{"durationSeconds": 5, "seconds": 6},
		{"generateAudio": true, "generate_audio": false},
		{"resolutionName": "720p", "resolution": "1080p"},
	} {
		fields["model"], fields["prompt"] = "video", "test"
		_, err := parseVideoCompatBoth(t, fields)
		require.ErrorContains(t, err, "disagree")
	}
	got, err = parseVideoCompatBoth(t, map[string]any{"model": "video", "prompt": "test", "mode": "frames", "firstFrame": "https://example.com/a.png", "lastFrame": "https://example.com/b.png"})
	require.NoError(t, err)
	require.Equal(t, "frames2video", got.Mode)
	require.Equal(t, "https://example.com/b.png", got.LastFrameURL)
}

func TestVideoExplicitResolutionRetainsSizeOrientation(t *testing.T) {
	got, err := parseVideoCompatBoth(t, map[string]any{"model": "grok-imagine-video-1.5-6s", "prompt": "test", "size": "720x1280", "resolution_name": "720p"})
	require.NoError(t, err)
	require.Equal(t, "9:16", got.AspectRatio)
	require.Equal(t, "720p", got.Resolution)
	for _, size := range []string{"3840x2160", "640x360", "360x640", "2160x3840"} {
		for _, explicit := range []bool{false, true} {
			fields := map[string]any{"model": "video", "prompt": "test", "size": size}
			if explicit {
				fields["resolution"] = "1080p"
			}
			_, err := parseVideoCompatBoth(t, fields)
			require.Error(t, err, size)
		}
	}
}
