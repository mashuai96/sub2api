package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVeoJSONFailurePreservesOriginalCode(t *testing.T) {
	for _, body := range []string{
		`{"status":"failed","error":{"code":"video_generation_failed","message":"video generation failed"}}`,
		`{"status":"failed","data":{"error":{"code":"video_generation_failed","message":"video generation failed"}}}`,
	} {
		account := &Account{Credentials: map[string]any{"base_url": "https://video.invalid", "api_key": "synthetic-only",
			"video_protocol_config": JSONVideoConfig{SubmitPath: "/jobs", QueryPath: "/jobs/{id}", TaskIDPath: "id", StatusPath: "status", URLPath: "url", ErrorPath: "error.message||data.error.message"}}}
		rt := newVideoRuntime(account, videoJSONHTTP(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
		}))
		progress, err := (&JSONVideoProvider{}).Query(context.Background(), rt, "existing-task")
		require.NoError(t, err)
		require.Equal(t, VideoTaskFailed, progress.Status)
		require.Equal(t, "video_generation_failed", progress.Error.Code)
		require.Equal(t, "video generation failed", progress.Error.Message)
		require.Equal(t, 200, progress.Error.UpstreamStatus)
	}
}

func TestVeoFailureViewClarifiesPollingSuccessWithoutChangingTask(t *testing.T) {
	task := &VideoTask{Status: VideoTaskFailed, HTTPStatus: 502,
		Error: json.RawMessage(`{"code":"VIDEO_GENERATION_FAILED","message":"video generation failed","upstream_code":"VIDEO_GENERATION_FAILED","upstream_status":200}`)}
	original := append([]byte(nil), task.Error...)
	view := videoTaskToView(task)
	var detail VideoError
	require.NoError(t, json.Unmarshal(view.Error, &detail))
	require.Equal(t, "failed", view.Status)
	require.Contains(t, detail.Message, "without a specific reason")
	require.Contains(t, detail.Hint, "Do not automatically resubmit")
	require.Equal(t, 200, detail.UpstreamStatus)
	require.Equal(t, 502, task.HTTPStatus)
	require.Equal(t, original, []byte(task.Error))
}

func TestVideoSpecificationsAreNotMeasuredOutput(t *testing.T) {
	duration, resolution := 8, "1080p"
	task := &VideoTask{Status: VideoTaskSucceeded, EstimatedResolution: resolution, EstimatedDurationSec: duration,
		Resolution: &resolution, DurationSeconds: &duration,
		RequestPayload: json.RawMessage(`{"size":"1920x1080","prompt":"private"}`),
		Result:         json.RawMessage(`{"url":"/own/video","resolution":"1080p","duration_seconds":8}`)}
	original, _ := json.Marshal(task)
	view := videoTaskToView(task)
	require.Equal(t, "1920x1080", view.Specifications.RequestedSize)
	require.Equal(t, "1080p", view.Specifications.BillingResolution)
	require.False(t, view.Specifications.FileVerified)
	require.Equal(t, "billing_metadata_not_file_measurement", view.Video.ResolutionSource)
	after, _ := json.Marshal(task)
	require.JSONEq(t, string(original), string(after))
	viewJSON, _ := json.Marshal(view)
	require.NotContains(t, string(viewJSON), "private")
	task.RequestPayload = json.RawMessage(`{"size":"https://private.invalid?token=secret"}`)
	require.Empty(t, videoTaskSpecifications(task).RequestedSize)
}

func TestVeoUndocumentedBooleansRequireExplicitOmission(t *testing.T) {
	for _, fields := range [][]string{{"generate_audio"}, {"watermark"}, {"generate_audio", "watermark"}} {
		err := unsupportedVideoFieldsError("veo-3.1-1080p", "fields", fields, []string{"size"}, "unsupported options")
		var detail *VideoParameterError
		require.ErrorAs(t, err, &detail)
		require.Equal(t, fields, detail.OmitFields)
		require.Contains(t, err.Error(), "false still supplies a value")
	}
	err := unsupportedVideoFieldsError("other", "fields", []string{"watermark", "seed"}, []string{"size"}, "unsupported options")
	require.Empty(t, err.(*VideoParameterError).OmitFields)
}

func TestVeoConfiguredOrientationMappingPreservesRequestedTier(t *testing.T) {
	profile := VideoModelCapability{Model: "veo-3.1-1080p", GeometryEncoding: "size", DefaultResolution: "1080p"}
	account := &Account{Credentials: map[string]any{"video_model_capabilities": []VideoModelCapability{profile}}}
	cfg := &JSONVideoConfig{BasePayload: VideoProtocolOpenAIVideo, Rules: []VideoFieldRule{
		{From: "mode", Action: "omit", Reason: "Mode follows media"},
		{From: "size", To: "size", Action: "map", Type: "string", Values: map[string]string{
			"1920x1080": "1280x720", "1080x1920": "720x1280", "1280x720": "1280x720", "720x1280": "720x1280"},
			Reason: "Provider size encodes orientation; model selects output tier"},
	}}
	for _, tc := range []struct{ size, ratio, want string }{
		{"1920x1080", "16:9", "1280x720"}, {"1080x1920", "9:16", "720x1280"},
		{"", "16:9", "1280x720"}, {"", "9:16", "720x1280"}, {"", "", "1280x720"},
	} {
		req := VideoRequest{Model: profile.Model, Prompt: "test", Resolution: "1080p", ResolutionExplicit: true,
			DurationSec: 8, Mode: "text2video", Size: tc.size, AspectRatio: tc.ratio}
		payload, trace, err := buildConfiguredVideoPayload(cfg, account, req)
		require.NoError(t, err)
		var body map[string]any
		require.NoError(t, json.Unmarshal(payload, &body))
		require.Equal(t, tc.want, body["size"])
		require.Equal(t, "8", body["seconds"])
		require.Equal(t, "veo-3.1-1080p", body["model"])
		require.Equal(t, "1080p", req.Resolution)
		require.Equal(t, tc.size, req.Size)
		require.NotContains(t, body, "generate_audio")
		require.NotContains(t, body, "watermark")
		require.True(t, len(trace) > 0)
	}
}
