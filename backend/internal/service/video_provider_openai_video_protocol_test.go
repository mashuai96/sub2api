package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// 上游字段名必须是 OpenAI Videos 协议的那一套：seconds / input_reference / images。
// 写成 duration / image / reference_images 时上游会静默忽略，表现为"参数传了但没生效"。
func TestBuildOpenAIVideoPayloadUsesProtocolFieldNames(t *testing.T) {
	seed := int64(42)
	payload := buildOpenAIVideoPayload(VideoRequest{
		Model:              "wan3.0-video",
		Prompt:             "rainy neon street",
		DurationSec:        5,
		Resolution:         "720p",
		ResolutionExplicit: true,
		AspectRatio:        "16:9",
		ImageURL:           "https://example.com/first.png",
		ReferenceURLs:      []string{"https://example.com/ref-1.png", "https://example.com/ref-2.png"},
		NegativePrompt:     "blurry",
		Seed:               &seed,
	})

	require.Equal(t, "wan3.0-video", payload["model"])
	require.Equal(t, "rainy neon street", payload["prompt"])
	require.Equal(t, "5", payload["seconds"], "seconds 必须是字符串，且不能叫 duration")
	require.NotContains(t, payload, "duration")
	require.Equal(t, "720p", payload["resolution"])
	require.Equal(t, "16:9", payload["aspect_ratio"])
	require.Equal(t, "https://example.com/first.png", payload["input_reference"], "参考图字段名必须是 input_reference")
	require.NotContains(t, payload, "image")
	require.Equal(t, []string{"https://example.com/ref-1.png", "https://example.com/ref-2.png"}, payload["images"], "多图字段名必须是 images")
	require.NotContains(t, payload, "reference_images")
	require.Equal(t, "blurry", payload["negative_prompt"])
	require.Equal(t, seed, payload["seed"])
}

// size 与 resolution 是同一维度的两种写法，同时发会互相覆盖；
// Default encoding keeps size; model profiles can opt into required resolution.
func TestBuildOpenAIVideoPayloadPrefersSizeAndHidesBillingFallback(t *testing.T) {
	withSize := buildOpenAIVideoPayload(VideoRequest{
		Model: "veo-3.1", Prompt: "x", Size: "1280x720", Resolution: "720p",
	})
	require.Equal(t, "1280x720", withSize["size"])
	require.NotContains(t, withSize, "resolution")

	// 计费兜底填的 480p 只用于估价，绝不能外发
	fallback := buildOpenAIVideoPayload(VideoRequest{
		Model: "veo-3.1", Prompt: "x", Resolution: VideoBillingResolution480P,
	})
	require.NotContains(t, fallback, "resolution")

	// 客户端显式传的分辨率要照发
	explicit := buildOpenAIVideoPayload(VideoRequest{
		Model: "wan3.0-video", Prompt: "x", Resolution: "1080p", ResolutionExplicit: true,
	})
	require.Equal(t, "1080p", explicit["resolution"])
}

func TestVideoRequiredResolutionProfilePreservesCanvasGeometry(t *testing.T) {
	profile := VideoModelCapability{Model: "grok-imagine-video-1.5-6s", GeometryEncoding: "resolution", DefaultResolution: "720p"}
	for _, req := range []VideoRequest{
		{Model: profile.Model, Size: "1280x720", Resolution: "720p", ResolutionExplicit: true, AspectRatio: "16:9"},
		{Model: profile.Model, Size: "1080x1920", Resolution: "1080p", AspectRatio: "9:16"},
		{Model: profile.Model, Resolution: "480p"},
	} {
		payload := buildOpenAIVideoPayload(req)
		require.NoError(t, applyOpenAIVideoProfile(payload, req, profile))
		require.NotContains(t, payload, "size")
		if req.Size == "" {
			require.Equal(t, "720p", payload["resolution"])
		} else {
			require.Equal(t, req.Resolution, payload["resolution"])
		}
		if req.AspectRatio != "" {
			require.Equal(t, req.AspectRatio, payload["aspect_ratio"])
		}
	}
	account := &Account{Credentials: map[string]any{"video_model_capabilities": []VideoModelCapability{profile}}}
	_, err := videoModelCapabilities(account)
	require.NoError(t, err)
}

func TestParseOpenAIVideoStatusMapsProtocolStates(t *testing.T) {
	for _, tc := range []struct {
		body string
		want VideoTaskStatus
	}{
		{`{"status":"queued"}`, VideoTaskProcessing},
		{`{"status":"in_progress","progress":37}`, VideoTaskProcessing},
		{`{"status":"completed","progress":100}`, VideoTaskSucceeded},
		{`{"status":"failed","error":{"code":"moderation","message":"blocked"}}`, VideoTaskFailed},
		{`{"status":"expired"}`, VideoTaskExpired},
		{`{"status":"canceled"}`, VideoTaskCanceled},
	} {
		got := parseOpenAIVideoStatus([]byte(tc.body))
		require.Equal(t, tc.want, got.Status, tc.body)
	}
}

// 完成态允许没有 URL：OpenAI Videos 的正常形态是视频在 /content 后面，
// 由 Query 补齐取流地址。这里若判失败，等于把所有 yy2img 类上游的成功任务判死。
func TestParseOpenAIVideoStatusAllowsCompletedWithoutURL(t *testing.T) {
	progress := parseOpenAIVideoStatus([]byte(`{"status":"completed","progress":100}`))
	require.Equal(t, VideoTaskSucceeded, progress.Status)
	require.NotNil(t, progress.Result)
	require.Empty(t, progress.Result.UpstreamURL)
	require.Equal(t, "video/mp4", progress.Result.ContentType)
}

func TestParseOpenAIVideoStatusKeepsInlineURL(t *testing.T) {
	progress := parseOpenAIVideoStatus([]byte(`{"status":"completed","video":{"url":"https://cdn.example.com/a.mp4"}}`))
	require.Equal(t, VideoTaskSucceeded, progress.Status)
	require.Equal(t, "https://cdn.example.com/a.mp4", progress.Result.UpstreamURL)
}

// 对外状态必须是协议值，否则按文档写的客户端永远判不出终态。
func TestOpenAIVideoStatusMapping(t *testing.T) {
	require.Equal(t, "queued", openAIVideoStatus(VideoTaskQueued))
	require.Equal(t, "in_progress", openAIVideoStatus(VideoTaskProcessing))
	require.Equal(t, "completed", openAIVideoStatus(VideoTaskSucceeded))
	require.Equal(t, "failed", openAIVideoStatus(VideoTaskFailed))
	require.Equal(t, "failed", openAIVideoStatus(VideoTaskExpired))
	require.Equal(t, "canceled", openAIVideoStatus(VideoTaskCanceled))
}
