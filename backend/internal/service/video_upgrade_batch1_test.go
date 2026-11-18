package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestVideoUpgradeRejectsIgnoredFields(t *testing.T) {
	for _, req := range []VideoRequest{{Size: "1280x720"}, {NegativePrompt: "not rain"}, {Quality: "high"}} {
		require.Error(t, validateVideoProtocolFields(VideoProtocolSeedanceArk, req))
	}
	require.Error(t, validateVideoProtocolFields(VideoProtocolGrok, VideoRequest{LastFrameURL: "https://example.invalid/a.png"}))
	require.NoError(t, validateVideoProtocolFields(VideoProtocolSeedanceArk, VideoRequest{ImageURL: "first", LastFrameURL: "last"}))
}

func TestVideoUpgradeModelCapability(t *testing.T) {
	a := &Account{Credentials: map[string]any{"video_protocol": VideoProtocolSeedanceArk, "video_model_capabilities": []VideoModelCapability{{Model: "video-*", MinDuration: 4, MaxDuration: 15, DefaultDuration: 6, Durations: []int{6, 15}, Resolutions: []string{"720p"}, Fields: []string{"generate_audio"}}}}}
	req := VideoRequest{Model: "video-one", Prompt: "test", DurationSec: 15, Resolution: "720p"}
	cap, err := resolveVideoCapability(a, NewSeedanceVideoProvider(nil), req)
	require.NoError(t, err)
	require.Equal(t, 15, cap.MaxDurationSec)
	req.DurationSec = 5
	_, err = resolveVideoCapability(a, NewSeedanceVideoProvider(nil), req)
	require.Error(t, err)
	req.DurationSec = 6
	req.Model = "other"
	_, err = resolveVideoCapability(a, NewSeedanceVideoProvider(nil), req)
	require.Error(t, err)
	req.Model = "video-one"
	req.ImageURL = "first"
	_, err = resolveVideoCapability(a, NewSeedanceVideoProvider(nil), req)
	require.Error(t, err)
}

func TestVideoUpgradeStrictPricesAndSurcharges(t *testing.T) {
	zero, one, factor := 0.0, 1.0, 1.5
	audio, reference := true, true
	req := VideoRequest{Model: "video", DurationSec: 8, Resolution: "720p", GenerateAudio: &audio, ReferenceVideos: []string{"https://example.invalid/a.mp4"}}
	require.Error(t, requireExplicitVideoPrice(nil, req))
	require.NoError(t, requireExplicitVideoPrice(&VideoGroupPricing{Price720P: &zero}, req))
	require.Error(t, requireExplicitVideoPrice(&VideoGroupPricing{Mode: VideoPricingPerRequest, Price720P: &one}, req))
	p := &VideoGroupPricing{Mode: VideoPricingPerSecond, Strict: true, Rules: []VideoPriceRule{{Model: "video", Mode: VideoPricingPerSecond, UnitPrice: 0.2, GenerateAudio: &audio, HasReferenceVideo: &reference, PriceMultiplier: &factor}}}
	require.NoError(t, requireExplicitVideoPrice(p, req))
	cost, _ := (&BillingService{}).CalculateVideoRequestCost(p.Mode, req, p, 0.5)
	require.InDelta(t, 2.4, cost.TotalCost, 0.000001)
	require.InDelta(t, 1.2, cost.ActualCost, 0.000001)
	frozen, err := (&BillingService{}).freezeVideoPricing("video", p)
	require.NoError(t, err)
	require.Nil(t, frozen.Price720P)
	req.ReferenceVideos = nil
	require.Error(t, requireExplicitVideoPrice(p, req))
}

func TestVideoUpgradeSeedanceForwardsReferenceMedia(t *testing.T) {
	audio := true
	a := &Account{Credentials: map[string]any{"base_url": "https://video.invalid", "api_key": "synthetic"}}
	rt := newVideoRuntime(a, videoJSONHTTP(func(r *http.Request) (*http.Response, error) {
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, true, body["generate_audio"])
		content := body["content"].([]any)
		require.Len(t, content, 4)
		require.Equal(t, "reference_image", content[1].(map[string]any)["role"])
		require.Equal(t, "reference_video", content[2].(map[string]any)["role"])
		require.Equal(t, "reference_audio", content[3].(map[string]any)["role"])
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"id":"task-fixture"}`))}, nil
	}))
	_, _, err := NewSeedanceVideoProvider(nil).Submit(context.Background(), rt, VideoRequest{Model: "video", Prompt: "test", GenerateAudio: &audio, ReferenceURLs: []string{"image"}, ReferenceVideos: []string{"video"}, ReferenceAudio: []string{"audio"}})
	require.NoError(t, err)
}

func TestVideoUpgradeStorageRetryIsNotTerminal(t *testing.T) {
	u := "https://video.invalid/result.mp4"
	task := &VideoTask{TaskID: "vidtask_state", Status: VideoTaskFailed, UpstreamVideoURL: &u, ExpiresAt: time.Now().Add(time.Hour), Error: json.RawMessage(`{"code":"VIDEO_STORAGE_FAILED"}`)}
	view := videoTaskToView(task)
	require.Equal(t, "in_progress", view.Status)
	require.Equal(t, "storage_retry", view.Stage)
	require.True(t, view.Retryable)
	require.Nil(t, view.CompletedAt)
	require.Empty(t, view.Error)
	task.UpstreamVideoURL = nil
	require.Equal(t, "failed", videoTaskToView(task).Status)
}

func TestVideoUpgradeJSONSizeAndExtraMapping(t *testing.T) {
	cfg := JSONVideoConfig{SubmitPath: "/jobs", QueryPath: "/jobs/{id}", TaskIDPath: "id", StatusPath: "status", URLPath: "url", Fields: map[string]string{"model": "model", "prompt": "prompt", "duration": "parameters.duration", "resolution": "parameters.resolution", "size": "parameters.size"}, ExtraFields: []string{"watermark"}}
	a := &Account{Credentials: map[string]any{"video_protocol_config": cfg}}
	require.NoError(t, (&JSONVideoProvider{}).ValidateRequestForAccount(a, VideoRequest{Model: "video", Prompt: "test", Size: "1280x720", Extra: map[string]any{"watermark": false}}))
}
