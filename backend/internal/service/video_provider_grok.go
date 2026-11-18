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

// GrokVideoProvider 适配 xAI 的异步视频协议。
//
// 端点：
//
//	POST /v1/videos/generations  → {"request_id": "..."}
//	POST /v1/videos/edits        → {"request_id": "..."}
//	POST /v1/videos/extensions   → {"request_id": "..."}
//	GET  /v1/videos/{request_id} → {"status":"pending|done|failed|expired", "video":{...}}
//
// 关键约束（来自 xAI 官方文档与现有代码注释）：
//   - 状态响应**不返回分辨率**，只能沿用提交时的请求值；
//   - 审核拦截（video.respect_moderation=false）与计费失败（cost_in_usd_ticks>0）
//     都映射为 succeeded + moderated，因为上游已经收费。
type GrokVideoProvider struct {
	cfg *config.Config
}

func NewGrokVideoProvider(cfg *config.Config) *GrokVideoProvider {
	return &GrokVideoProvider{cfg: cfg}
}

func (p *GrokVideoProvider) Name() string { return VideoProtocolGrok }

func (p *GrokVideoProvider) Capability() VideoCapability {
	return VideoCapability{
		Resolutions:        []string{VideoBillingResolution480P, VideoBillingResolution720P, VideoBillingResolution1080P},
		MinDurationSec:     VideoBillingMinDurationSeconds,
		MaxDurationSec:     VideoBillingMaxDurationSeconds,
		DefaultDurationSec: VideoBillingDefaultDurationSeconds,
		SupportsEdit:       true,
		SupportsExtension:  true,
		BillsOnModeration:  true,
	}
}

func (p *GrokVideoProvider) Submit(ctx context.Context, rt *VideoRuntime, req VideoRequest) (string, json.RawMessage, error) {
	if rt == nil || rt.Account == nil {
		return "", nil, errors.New("video runtime is not initialized")
	}
	if rt.Account.Platform != PlatformGrok {
		return "", nil, fmt.Errorf("grok video provider requires a grok account, got %s", rt.Account.Platform)
	}
	if strings.TrimSpace(rt.Credential) == "" {
		return "", nil, errors.New("grok account has no usable credential")
	}

	endpoint := GrokMediaEndpointVideosGenerations
	payload := map[string]any{
		"model":  req.Model,
		"prompt": req.Prompt,
	}
	if req.DurationSec > 0 {
		payload["duration"] = req.DurationSec
	}
	if resolution := strings.TrimSpace(req.Resolution); resolution != "" {
		payload["resolution"] = resolution
	}
	if aspect := strings.TrimSpace(req.AspectRatio); aspect != "" {
		payload["aspect_ratio"] = aspect
	}
	if image := strings.TrimSpace(req.ImageURL); image != "" {
		payload["image"] = image
	}
	if len(req.ReferenceURLs) > 0 {
		payload["reference_images"] = req.ReferenceURLs
	}
	if req.Seed != nil {
		payload["seed"] = *req.Seed
	}

	targetURL, err := buildGrokMediaURL(rt.Account, p.cfg, endpoint, "")
	if err != nil {
		return "", nil, fmt.Errorf("build grok video url: %w", err)
	}

	resp, err := doVideoUpstream(ctx, rt, http.MethodPost, targetURL, payload, nil)
	if err != nil {
		return "", nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", resp.Body, newVideoUpstreamFailure(resp, rt)
	}

	taskID := firstNonEmptyValue(
		gjsonString(resp.Body, "request_id"),
		gjsonString(resp.Body, "id"),
		gjsonString(resp.Body, "data.request_id"),
	)
	if taskID == "" {
		return "", resp.Body, fmt.Errorf("%w: xAI did not return a request_id", ErrVideoSubmitOutcomeUnknown)
	}
	return taskID, resp.Body, nil
}

func (p *GrokVideoProvider) Query(ctx context.Context, rt *VideoRuntime, providerTaskID string) (VideoProgress, error) {
	if rt == nil || rt.Account == nil {
		return VideoProgress{}, errors.New("video runtime is not initialized")
	}
	if strings.TrimSpace(providerTaskID) == "" {
		return VideoProgress{}, errors.New("provider task id is required")
	}

	targetURL, err := buildGrokMediaURL(rt.Account, p.cfg, GrokMediaEndpointVideoStatus, providerTaskID)
	if err != nil {
		return VideoProgress{}, fmt.Errorf("build grok video status url: %w", err)
	}

	resp, err := doVideoUpstream(ctx, rt, http.MethodGet, targetURL, nil, nil)
	if err != nil {
		return VideoProgress{}, err
	}
	// 404 说明上游已清理该任务（超过保留期），按过期处理而不是失败。
	if resp.StatusCode == http.StatusNotFound {
		return VideoProgress{Status: VideoTaskExpired, Raw: resp.Body}, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return VideoProgress{}, newVideoUpstreamFailure(resp, rt)
	}

	return videoProgressWithUpstreamStatus(parseGrokVideoStatus(resp.Body), resp.StatusCode), nil
}

// parseGrokVideoStatus 把 xAI 的状态响应映射成统一状态。
func parseGrokVideoStatus(body []byte) VideoProgress {
	status := strings.ToLower(gjsonString(body, "status"))
	switch status {
	case "pending", "queued", "running", "processing":
		progress := int(gjson.GetBytes(body, "progress").Int())
		if progress < 0 {
			progress = 0
		}
		if progress > 99 {
			progress = 99
		}
		return VideoProgress{Status: VideoTaskProcessing, Progress: progress, Raw: body}

	case "done", "completed", "succeeded":
		videoURL := gjsonString(body, "video.url")
		respectModeration := gjson.GetBytes(body, "video.respect_moderation")
		// 审核拦截：上游不给 url，且 respect_moderation 明确为 false。
		if videoURL == "" && respectModeration.Exists() && !respectModeration.Bool() {
			return VideoProgress{
				Status: VideoTaskSucceeded, Progress: 100, Raw: body,
				Result: &VideoResult{Moderated: true},
			}
		}
		if videoURL == "" {
			// done 但没有 url，既不是正常产出也不是明确的拦截，按失败处理。
			return VideoProgress{
				Status: VideoTaskFailed, Raw: body,
				Error: &VideoError{Code: "video_missing", Message: "upstream reported done without a video url"},
			}
		}
		return VideoProgress{
			Status: VideoTaskSucceeded, Progress: 100, Raw: body,
			Result: &VideoResult{
				UpstreamURL: videoURL,
				ContentType: "video/mp4",
				DurationSec: int(gjson.GetBytes(body, "video.duration").Int()),
				Resolution:  normalizeVideoTaskResolution(gjsonString(body, "video.resolution")),
			},
		}

	case "failed", "error":
		// 计费失败：上游已经扣钱（cost_in_usd_ticks>0），必须照常结算。
		if gjson.GetBytes(body, "cost_in_usd_ticks").Int() > 0 {
			return VideoProgress{
				Status: VideoTaskSucceeded, Progress: 100, Raw: body,
				Result: &VideoResult{Moderated: true},
			}
		}
		return VideoProgress{
			Status: VideoTaskFailed, Raw: body,
			Error: &VideoError{
				Code:    firstNonEmptyValue(gjsonString(body, "error.code"), "upstream_failed"),
				Message: firstNonEmptyValue(gjsonString(body, "error.message"), "video generation failed"),
			},
		}

	case "expired":
		return VideoProgress{Status: VideoTaskExpired, Raw: body}
	}

	// 未知状态：保守地当作仍在处理，让客户端继续轮询；
	// 超过 expires_at 后由清扫任务终结，不会永久悬挂。
	return VideoProgress{Status: VideoTaskProcessing, Raw: body}
}
