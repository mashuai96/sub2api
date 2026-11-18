package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVideoCompatDurableResolutionAndOutbound(t *testing.T) {
	no := false
	original := VideoRequest{Model: "video", Prompt: "test", DurationSec: 5, Resolution: "720p", ResolutionExplicit: true, Mode: "reference", ReferenceVideos: []string{"https://e.com/v.mp4"}, Watermark: &no, GenerateAudio: &no, ReasoningEffort: "low"}
	encoded, err := json.Marshal(original)
	require.NoError(t, err)
	var restored VideoRequest
	require.NoError(t, json.Unmarshal(encoded, &restored))
	require.Equal(t, original, restored)
	require.NotContains(t, videoOptionalFields(restored), "resolution_explicit")
	a := &Account{Credentials: map[string]any{"base_url": "https://video.invalid", "api_key": "synthetic"}}
	calls := 0
	rt := newVideoRuntime(a, videoJSONHTTP(func(r *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "/v1/videos", r.URL.Path)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, "720p", body["resolution"])
		require.Equal(t, false, body["watermark"])
		require.Equal(t, false, body["generate_audio"])
		require.Equal(t, "low", body["reasoning_effort"])
		require.NotContains(t, body, "resolution_explicit")
		require.NotContains(t, body, "mode")
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"id":"fixture"}`))}, nil
	}))
	_, _, err = NewOpenAIVideoProvider().Submit(context.Background(), rt, restored)
	require.NoError(t, err)
	require.Equal(t, 1, calls)
}

func TestVideoCompatModelDialects(t *testing.T) {
	req := VideoRequest{Model: "veo-3.1", ImageURL: "first", LastFrameURL: "last", Resolution: "720p", ResolutionExplicit: true, AspectRatio: "9:16"}
	payload := buildOpenAIVideoPayload(req)
	require.NoError(t, applyOpenAIVideoProfile(payload, req, VideoModelCapability{FrameEncoding: "images", GeometryEncoding: "size"}))
	require.Equal(t, []string{"first", "last"}, payload["images"])
	require.Equal(t, "720x1280", payload["size"])
	for _, key := range []string{"input_reference", "last_frame", "resolution", "aspect_ratio", "mode"} {
		require.NotContains(t, payload, key)
	}
	payload = buildOpenAIVideoPayload(req)
	require.NoError(t, applyOpenAIVideoProfile(payload, req, VideoModelCapability{FrameEncoding: "first_last_frame"}))
	require.Equal(t, "first", payload["first_frame"])
	require.Equal(t, "last", payload["last_frame"])
	require.NotContains(t, payload, "input_reference")
}

func TestVideoCompatProfileProtectsMediaAndUnsupportedOptions(t *testing.T) {
	p := VideoModelCapability{Model: "video", MinDuration: 1, MaxDuration: 15, DefaultDuration: 5, Resolutions: []string{"720p"}, Fields: []string{"image", "reference_images", "last_frame", "aspect_ratio"}, MaxReferenceImages: 2, MinReferenceImages: 1, Modes: []string{"image2video", "frames2video"}, AspectRatios: []string{"16:9", "9:16"}}
	a := &Account{Credentials: map[string]any{"video_model_capabilities": []VideoModelCapability{p}}}
	base := VideoRequest{Model: "video", Prompt: "test", DurationSec: 5, Resolution: "720p", ImageURL: "first", LastFrameURL: "last", Mode: "frames2video"}
	_, err := resolveVideoCapability(a, NewOpenAIVideoProvider(), base)
	require.NoError(t, err)
	for _, change := range []func(*VideoRequest){
		func(r *VideoRequest) { r.ReferenceURLs = []string{"third"} },
		func(r *VideoRequest) { r.ImageURL = ""; r.LastFrameURL = "" },
		func(r *VideoRequest) { r.Mode = "reference" },
		func(r *VideoRequest) { r.AspectRatio = "1:1" },
		func(r *VideoRequest) { v := false; r.Watermark = &v },
	} {
		r := base
		change(&r)
		_, err := resolveVideoCapability(a, NewOpenAIVideoProvider(), r)
		require.Error(t, err)
	}
}

func TestVideoCompatLegacyJSONExtraAndInternalFlags(t *testing.T) {
	cfg := JSONVideoConfig{SubmitPath: "/jobs", QueryPath: "/jobs/{id}", TaskIDPath: "id", StatusPath: "status", URLPath: "url", Fields: map[string]string{"model": "model", "prompt": "prompt", "duration": "duration", "resolution": "resolution"}, ExtraFields: []string{"watermark"}}
	a := &Account{Credentials: map[string]any{"video_protocol_config": cfg}}
	no := false
	req := VideoRequest{Model: "video", Prompt: "test", Resolution: "720p", ResolutionExplicit: true, Watermark: &no}
	require.NoError(t, (&JSONVideoProvider{}).ValidateRequestForAccount(a, req))
	req.Watermark = nil
	req.Extra = map[string]any{"watermark": false}
	require.NoError(t, (&JSONVideoProvider{}).ValidateRequestForAccount(a, req))
}

func TestVideoCompatDefaultResolutionPricesTheSubmittedOutput(t *testing.T) {
	s, _, provider, account := auditVideoFixture(t)
	account.Credentials["video_model_capabilities"] = []VideoModelCapability{{Model: "public-video", DefaultResolution: "720p", Resolutions: []string{"720p"}}}
	pricing := s.pricing.(*auditVideoPricing).pricing
	low, high := 0.1, 0.3
	pricing.Price480P, pricing.Price720P = &low, &high
	id := int64(1)
	req := VideoRequest{Model: "public-video", Prompt: "test", DurationSec: 5, Resolution: "480p"}
	task, err := s.Create(context.Background(), CreateInput{UserID: 1, APIKeyID: 1, GroupID: &id, Account: account, Protocol: provider.Name(), Request: req})
	require.NoError(t, err)
	require.Equal(t, "720p", task.EstimatedResolution)
	require.Equal(t, "720p", provider.lastRequest.Resolution)
	var submitted VideoRequest
	require.NoError(t, json.Unmarshal(task.RequestPayload, &submitted))
	require.Equal(t, req, submitted)
	require.Greater(t, *task.HoldAmount, 0.1*5)
	provider.result.Result.DurationSec = 5
	out, err := s.Get(context.Background(), VideoTaskOwner{UserID: 1, APIKeyID: 1}, task.TaskID)
	require.NoError(t, err)
	require.NotNil(t, out.Settlement)
	require.InDelta(t, 1.5, out.Settlement.Cost.ActualCost, 0.000001)
}

func TestVideoCompatCanvasUnsupportedOptionsReportedTogether(t *testing.T) {
	profile := VideoModelCapability{Model: "seedance2.0-933-V", MinDuration: 5, MaxDuration: 15, DefaultDuration: 5,
		Resolutions: []string{"480p", "720p"}, Modes: []string{"text2video", "reference"},
		Fields:       []string{"size", "aspect_ratio", "image", "reference_images", "reference_videos", "reference_audio"},
		AspectRatios: []string{"16:9", "9:16"}}
	a := &Account{Credentials: map[string]any{"video_model_capabilities": []VideoModelCapability{profile}}}
	yes, no := true, false
	req := VideoRequest{Model: profile.Model, Prompt: "test", DurationSec: 6, Resolution: "480p", ResolutionExplicit: true,
		Size: "854x480", AspectRatio: "16:9", Mode: "text2video", GenerateAudio: &yes, Watermark: &no}
	_, err := resolveVideoCapability(a, NewOpenAIVideoProvider(), req)
	require.ErrorContains(t, err, "video fields generate_audio, watermark are not enabled for model seedance2.0-933-V")
	var detail *VideoParameterError
	require.ErrorAs(t, err, &detail)
	require.Equal(t, []string{"generate_audio", "watermark"}, detail.Received)
	require.Equal(t, profile.Fields, detail.Allowed)
	require.True(t, *req.GenerateAudio)
	require.False(t, *req.Watermark)
	req.GenerateAudio, req.Watermark = nil, nil
	cap, err := resolveVideoCapability(a, NewOpenAIVideoProvider(), req)
	require.NoError(t, err)
	require.NoError(t, ValidateVideoRequest(cap, req))
	payload := buildOpenAIVideoPayload(req)
	require.NoError(t, applyOpenAIVideoProfile(payload, req, profile))
	require.Equal(t, "854x480", payload["size"])
	require.Equal(t, "16:9", payload["aspect_ratio"])
	require.Equal(t, "6", payload["seconds"])
	require.NotContains(t, payload, "mode")
	require.NotContains(t, payload, "resolution")
	require.NotContains(t, payload, "generate_audio")
	require.NotContains(t, payload, "watermark")
	req.Mode, req.ImageURL, req.LastFrameURL = "frames2video", "first", "last"
	_, err = resolveVideoCapability(a, NewOpenAIVideoProvider(), req)
	require.ErrorContains(t, err, "video mode frames2video is not supported")
}

func TestVideoCompatCanvasAllowedOptionsForwardUnchanged(t *testing.T) {
	for _, audio := range []bool{true, false} {
		for _, watermark := range []bool{false, true} {
			t.Run(fmt.Sprintf("audio=%t/watermark=%t", audio, watermark), func(t *testing.T) {
				profile := VideoModelCapability{Model: "seedance2.0-933-V", MinDuration: 5, MaxDuration: 15, DefaultDuration: 5,
					Resolutions: []string{"480p", "720p"}, Modes: []string{"text2video", "reference"},
					Fields:       []string{"size", "aspect_ratio", "image", "reference_images", "reference_videos", "reference_audio", "generate_audio", "watermark"},
					AspectRatios: []string{"16:9", "9:16"}}
				a := &Account{Credentials: map[string]any{"base_url": "https://video.invalid", "api_key": "synthetic", "video_model_capabilities": []VideoModelCapability{profile}}}
				req := VideoRequest{Model: profile.Model, Prompt: "test", DurationSec: 6, Resolution: "480p", ResolutionExplicit: true,
					Size: "854x480", AspectRatio: "16:9", Mode: "text2video", GenerateAudio: &audio, Watermark: &watermark}
				cap, err := resolveVideoCapability(a, NewOpenAIVideoProvider(), req)
				require.NoError(t, err)
				require.NoError(t, ValidateVideoRequest(cap, req))
				calls := 0
				rt := newVideoRuntime(a, videoJSONHTTP(func(r *http.Request) (*http.Response, error) {
					calls++
					require.Equal(t, "/v1/videos", r.URL.Path)
					var body map[string]any
					require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					require.Equal(t, map[string]any{"model": profile.Model, "prompt": "test", "seconds": "6", "size": "854x480",
						"aspect_ratio": "16:9", "generate_audio": audio, "watermark": watermark}, body)
					return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"id":"fixture-canvas"}`))}, nil
				}))
				id, _, err := NewOpenAIVideoProvider().Submit(context.Background(), rt, req)
				require.NoError(t, err)
				require.Equal(t, "fixture-canvas", id)
				require.Equal(t, 1, calls)
				req.NegativePrompt = "not enabled"
				_, err = resolveVideoCapability(a, NewOpenAIVideoProvider(), req)
				require.ErrorContains(t, err, "negative_prompt")
			})
		}
	}
}
