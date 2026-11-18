package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/tidwall/gjson"
)

// SeedanceVideoProvider 把火山方舟（Ark）的视频协议纳入统一任务层。
//
// 端点（base_url 自动补 /api/v3）：
//
//	POST {base}/api/v3/contents/generations/tasks       → {"id": "cgt-..."}
//	GET  {base}/api/v3/contents/generations/tasks/{id}  → {"status": "...", "content": {...}}
//
// 与透传路径（ForwardSeedance）的关系：
//   - 透传路径保留 Ark 原生协议，按 usage.completion_tokens 计费；
//   - 本 provider 走统一任务层，客户端用统一请求体，计费口径由分组
//     video_pricing_mode 决定（按秒 / 按次）。上游 token 用量保留在
//     任务的 Raw 响应里供对账，不参与定价。
type SeedanceVideoProvider struct {
	cfg *config.Config
}

func NewSeedanceVideoProvider(cfg *config.Config) *SeedanceVideoProvider {
	return &SeedanceVideoProvider{cfg: cfg}
}

func (p *SeedanceVideoProvider) Name() string { return VideoProtocolSeedanceArk }

func (p *SeedanceVideoProvider) Capability() VideoCapability {
	// Seedance 1.0 支持 480p/720p/1080p、5/10 秒；1.5 系扩展到 3–12 秒。
	// 这里取并集并允许下游收紧，避免把 1.5 的合法请求挡掉。
	return VideoCapability{
		Resolutions:        []string{VideoBillingResolution480P, VideoBillingResolution720P, VideoBillingResolution1080P},
		MinDurationSec:     3,
		MaxDurationSec:     12,
		DefaultDurationSec: 5,
		SupportsEdit:       false,
		SupportsExtension:  false,
		BillsOnModeration:  false,
	}
}

func (p *SeedanceVideoProvider) Submit(ctx context.Context, rt *VideoRuntime, req VideoRequest) (string, json.RawMessage, error) {
	base, err := p.requireBaseURL(rt)
	if err != nil {
		return "", nil, err
	}

	// Ark 的多模态输入走 content 数组；文生视频只放一个 text 项，
	// 图生视频追加 image_url 项。参数（duration/resolution）是顶层字段。
	content := make([]map[string]any, 0, 2)
	if prompt := strings.TrimSpace(req.Prompt); prompt != "" {
		content = append(content, map[string]any{"type": "text", "text": prompt})
	}
	if image := strings.TrimSpace(req.ImageURL); image != "" {
		content = append(content, map[string]any{
			"type":      "image_url",
			"image_url": map[string]string{"url": image},
			"role":      "first_frame",
		})
	}
	if req.LastFrameURL != "" {
		content = append(content, map[string]any{"type": "image_url", "image_url": map[string]string{"url": req.LastFrameURL}, "role": "last_frame"})
	}
	for _, input := range []struct {
		kind, role string
		urls       []string
	}{
		{"image_url", "reference_image", req.ReferenceURLs},
		{"video_url", "reference_video", req.ReferenceVideos},
		{"audio_url", "reference_audio", req.ReferenceAudio},
	} {
		for _, u := range input.urls {
			content = append(content, map[string]any{"type": input.kind, input.kind: map[string]string{"url": u}, "role": input.role})
		}
	}
	if len(content) == 0 {
		return "", nil, errors.New("prompt or image is required")
	}

	payload := map[string]any{
		"model":   req.Model,
		"content": content,
	}
	if req.DurationSec > 0 {
		payload["duration"] = req.DurationSec
	}
	if resolution := strings.TrimSpace(req.Resolution); resolution != "" {
		payload["resolution"] = resolution
	}
	if aspect := strings.TrimSpace(req.AspectRatio); aspect != "" {
		payload["ratio"] = aspect
	}
	if req.Seed != nil {
		payload["seed"] = *req.Seed
	}
	if req.GenerateAudio != nil {
		payload["generate_audio"] = *req.GenerateAudio
	}

	// Ark 要求显式 Content-Type，且不接受 Authorization 之外的额外头。
	resp, err := doVideoUpstream(ctx, rt, http.MethodPost, base+"/contents/generations/tasks", payload, nil)
	if err != nil {
		return "", nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", resp.Body, newVideoUpstreamFailure(resp, rt)
	}

	taskID := firstNonEmptyValue(
		gjsonString(resp.Body, "id"),
		gjsonString(resp.Body, "data.id"),
	)
	if taskID == "" {
		return "", resp.Body, fmt.Errorf("%w: Ark did not return a task id", ErrVideoSubmitOutcomeUnknown)
	}
	return taskID, resp.Body, nil
}

func (p *SeedanceVideoProvider) Query(ctx context.Context, rt *VideoRuntime, providerTaskID string) (VideoProgress, error) {
	base, err := p.requireBaseURL(rt)
	if err != nil {
		return VideoProgress{}, err
	}
	if strings.TrimSpace(providerTaskID) == "" {
		return VideoProgress{}, errors.New("provider task id is required")
	}

	target := base + "/contents/generations/tasks/" + arkPathEscape(providerTaskID)
	resp, err := doVideoUpstream(ctx, rt, http.MethodGet, target, nil, nil)
	if err != nil {
		return VideoProgress{}, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return VideoProgress{Status: VideoTaskExpired, Raw: resp.Body}, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return VideoProgress{}, newVideoUpstreamFailure(resp, rt)
	}

	return videoProgressWithUpstreamStatus(parseSeedanceStatus(resp.Body), resp.StatusCode), nil
}

func (p *SeedanceVideoProvider) requireBaseURL(rt *VideoRuntime) (string, error) {
	if rt == nil || rt.Account == nil {
		return "", errors.New("video runtime is not initialized")
	}
	base := strings.TrimRight(strings.TrimSpace(rt.BaseURL), "/")
	if base == "" {
		return "", errors.New("seedance_ark protocol requires a custom base_url on the account")
	}
	// 与透传路径 buildSeedanceURL 的规则一致：接受 origin、代理前缀或完整 Ark base。
	if !strings.HasSuffix(base, "/api/v3") && !strings.HasSuffix(base, "/v3") {
		base += "/api/v3"
	}
	return base, nil
}

// parseSeedanceStatus 把 Ark 的状态响应映射成统一状态。
//
// Ark 状态枚举：queued / running / succeeded / failed / cancelled。
// 产物在 content 对象里：video_url、resolution、duration（秒）。
// 任意字段缺失都回落到任务快照，由调用方（settle）兜底。
func parseSeedanceStatus(body []byte) VideoProgress {
	status := strings.ToLower(gjsonString(body, "status"))
	switch status {
	case "queued", "running", "pending", "processing", "in_progress":
		return VideoProgress{Status: VideoTaskProcessing, Raw: body}

	case "succeeded", "success", "done", "completed":
		videoURL := firstNonEmptyValue(
			gjsonString(body, "content.video_url"),
			gjsonString(body, "video_url"),
			gjsonString(body, "content.video.url"),
		)
		if videoURL == "" {
			return VideoProgress{
				Status: VideoTaskFailed, Raw: body,
				Error: &VideoError{Code: "video_missing", Message: "Ark reported success without a video url"},
			}
		}
		return VideoProgress{
			Status: VideoTaskSucceeded, Progress: 100, Raw: body,
			Result: &VideoResult{
				UpstreamURL: videoURL,
				ContentType: "video/mp4",
				DurationSec: int(firstNonZeroInt(
					int(gjson.GetBytes(body, "content.duration").Int()),
					int(gjson.GetBytes(body, "duration").Int()),
				)),
				Resolution: normalizeVideoTaskResolution(firstNonEmptyValue(
					gjsonString(body, "content.resolution"),
					gjsonString(body, "resolution"),
				)),
			},
		}

	case "failed", "error", "failure":
		return VideoProgress{
			Status: VideoTaskFailed, Raw: body,
			Error: &VideoError{
				Code:    firstNonEmptyValue(gjsonString(body, "error.code"), "upstream_failed"),
				Message: firstNonEmptyValue(gjsonString(body, "error.message"), gjsonString(body, "message"), "video generation failed"),
			},
		}

	case "cancelled", "canceled":
		return VideoProgress{Status: VideoTaskCanceled, Raw: body}

	case "expired":
		return VideoProgress{Status: VideoTaskExpired, Raw: body}
	}

	return VideoProgress{Status: VideoTaskProcessing, Raw: body}
}

// arkPathEscape 转义任务 ID（cgt-xxx 均为安全字符，防御性处理）。
func arkPathEscape(id string) string {
	replacer := strings.NewReplacer("/", "_", "?", "_", "#", "_", "%", "_")
	return replacer.Replace(id)
}
