package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

// OpenAIVideoProvider 适配「OpenAI Videos 形状」的异步视频协议。
//
// 判定标准（满足即可直接复用，无需写代码）：
//
//	POST {base}/v1/videos             → {"id": "..."} 或 {"request_id": "..."}
//	GET  {base}/v1/videos/{id}        → {"status": "...", "progress": 0..100}
//	GET  {base}/v1/videos/{id}/content → 视频二进制
//
// This adapter submits JSON to compatible aggregation gateways. It does not
// implement the official OpenAI multipart upstream submission protocol.
//
// 因此本 provider 不需要为每个模型写适配，只要严格按协议字段名转发：
// seconds / size / resolution / aspect_ratio / input_reference / images。
type OpenAIVideoProvider struct{}

func NewOpenAIVideoProvider() *OpenAIVideoProvider { return &OpenAIVideoProvider{} }

func (p *OpenAIVideoProvider) Name() string { return VideoProtocolOpenAIVideo }

func (p *OpenAIVideoProvider) Capability() VideoCapability {
	return VideoCapability{
		Resolutions:        []string{VideoBillingResolution480P, VideoBillingResolution720P, VideoBillingResolution1080P},
		MinDurationSec:     VideoBillingMinDurationSeconds,
		MaxDurationSec:     VideoBillingMaxDurationSeconds,
		DefaultDurationSec: VideoBillingDefaultDurationSeconds,
		SupportsEdit:       false,
		SupportsExtension:  false,
		// 兼容上游的审核行为不确定，默认按"不额外计费"处理，
		// 需要按次收费的运营可以在分组上配置。
		BillsOnModeration: false,
	}
}

func (p *OpenAIVideoProvider) Submit(ctx context.Context, rt *VideoRuntime, req VideoRequest) (string, json.RawMessage, error) {
	base, err := p.requireBaseURL(rt)
	if err != nil {
		return "", nil, err
	}

	payload := buildOpenAIVideoPayload(req)
	profile, err := matchingVideoProfile(rt.Account, req.Model)
	if err != nil {
		return "", nil, err
	}
	if err := applyOpenAIVideoProfile(payload, req, profile); err != nil {
		return "", nil, err
	}

	resp, err := doVideoUpstream(ctx, rt, http.MethodPost, base+"/v1/videos", payload, nil)
	if err != nil {
		return "", nil, err
	}
	// 老式中继只实现 /v1/videos/generations。404/405 是"没有这个路由"的
	// 明确信号，重试安全；其他错误码一律不重试——上游可能已经接单并计费。
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		resp, err = doVideoUpstream(ctx, rt, http.MethodPost, base+"/v1/videos/generations", payload, nil)
		if err != nil {
			return "", nil, err
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", resp.Body, newVideoUpstreamFailure(resp, rt)
	}

	taskID := firstNonEmptyValue(
		gjsonString(resp.Body, "id"),
		gjsonString(resp.Body, "request_id"),
		gjsonString(resp.Body, "data.id"),
		gjsonString(resp.Body, "task_id"),
	)
	if taskID == "" {
		return "", resp.Body, fmt.Errorf("%w: upstream did not return a task id", ErrVideoSubmitOutcomeUnknown)
	}
	return taskID, resp.Body, nil
}

func (p *OpenAIVideoProvider) Query(ctx context.Context, rt *VideoRuntime, providerTaskID string) (VideoProgress, error) {
	base, err := p.requireBaseURL(rt)
	if err != nil {
		return VideoProgress{}, err
	}
	if strings.TrimSpace(providerTaskID) == "" {
		return VideoProgress{}, errors.New("provider task id is required")
	}

	target := base + "/v1/videos/" + url.PathEscape(providerTaskID)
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

	progress := parseOpenAIVideoStatus(resp.Body)
	// OpenAI Videos 的完成响应只给状态，视频必须再从 /content 端点取。
	// 把该端点连同鉴权头交给转存器：它下载完就换成本地对象存储地址，
	// 上游地址和凭证都不会进入任务结果或对外响应。
	if progress.Status == VideoTaskSucceeded && progress.Result != nil &&
		strings.TrimSpace(progress.Result.UpstreamURL) == "" {
		progress.Result.UpstreamURL = base + "/v1/videos/" + url.PathEscape(providerTaskID) + "/content"
		headers := http.Header{}
		if token := strings.TrimSpace(rt.Credential); token != "" {
			headers.Set("Authorization", "Bearer "+token)
		}
		rt.Account.ApplyHeaderOverrides(headers)
		progress.Result.UpstreamHeaders = map[string]string{}
		for name := range headers {
			progress.Result.UpstreamHeaders[name] = headers.Get(name)
		}
	}
	return videoProgressWithUpstreamStatus(progress, resp.StatusCode), nil
}

// buildOpenAIVideoPayload 把归一化请求翻译成 OpenAI Videos 的字段名。
//
// Default encoding prefers size and never forwards a billing-only resolution
// fallback. A model profile may require resolution instead; that conversion
// happens after geometry validation so pricing and upstream requests agree.
func buildOpenAIVideoPayload(req VideoRequest) map[string]any {
	payload := map[string]any{
		"model":  req.Model,
		"prompt": req.Prompt,
	}

	// seconds 是协议字段名，官方 SDK 序列化为字符串；上游字符串与整数都接受，
	// 发字符串兼容性最好。
	if req.DurationSec > 0 {
		payload["seconds"] = strconv.Itoa(req.DurationSec)
	}
	if size := strings.TrimSpace(req.Size); size != "" {
		payload["size"] = size
	} else if resolution := strings.TrimSpace(req.Resolution); resolution != "" && req.ResolutionExplicit {
		payload["resolution"] = resolution
	}
	if aspect := strings.TrimSpace(req.AspectRatio); aspect != "" {
		payload["aspect_ratio"] = aspect
	}
	if image := strings.TrimSpace(req.ImageURL); image != "" {
		payload["input_reference"] = image
	}
	if lastFrame := strings.TrimSpace(req.LastFrameURL); lastFrame != "" {
		payload["last_frame"] = lastFrame
	}
	if len(req.ReferenceURLs) > 0 {
		payload["images"] = req.ReferenceURLs
	}
	if negative := strings.TrimSpace(req.NegativePrompt); negative != "" {
		payload["negative_prompt"] = negative
	}
	if req.Seed != nil {
		payload["seed"] = *req.Seed
	}
	if quality := strings.TrimSpace(req.Quality); quality != "" {
		payload["quality"] = quality
	}
	if req.GenerateAudio != nil {
		payload["generate_audio"] = *req.GenerateAudio
	}
	if req.Watermark != nil {
		payload["watermark"] = *req.Watermark
	}
	if req.ReasoningEffort != "" {
		payload["reasoning_effort"] = req.ReasoningEffort
	}
	if len(req.ReferenceVideos) > 0 {
		payload["reference_videos"] = req.ReferenceVideos
	}
	if len(req.ReferenceAudio) > 0 {
		payload["reference_audio"] = req.ReferenceAudio
	}
	return payload
}

// Aggregation gateways use different frame and geometry encodings even on the
// same /v1/videos route. The account profile declares the documented dialect.
func applyOpenAIVideoProfile(payload map[string]any, req VideoRequest, profile VideoModelCapability) error {
	if err := applyVideoBooleanPolicies(payload, req, profile); err != nil {
		return err
	}
	if req.LastFrameURL != "" {
		switch profile.FrameEncoding {
		case "images":
			if len(req.ReferenceURLs) > 0 {
				return errors.New("first/last frames cannot be mixed with reference images")
			}
			delete(payload, "input_reference")
			delete(payload, "last_frame")
			payload["images"] = []string{req.ImageURL, req.LastFrameURL}
		case "first_last_frame":
			delete(payload, "input_reference")
			payload["first_frame"] = req.ImageURL
		}
	}
	if profile.GeometryEncoding == "resolution" {
		// Some reseller models require resolution even when their docs only list size.
		// Geometry was normalized and checked before pricing; preserve that exact tier.
		delete(payload, "size")
		resolution := req.Resolution
		if !req.ResolutionExplicit && req.Size == "" && profile.DefaultResolution != "" {
			resolution = profile.DefaultResolution
		}
		if _, ok := LookupVideoBillingResolution(resolution); !ok {
			return errors.New("this video model requires a supported resolution")
		}
		payload["resolution"] = resolution
	} else if profile.GeometryEncoding == "size" {
		delete(payload, "resolution")
		delete(payload, "aspect_ratio")
		if req.Size == "" {
			resolution := req.Resolution
			if !req.ResolutionExplicit && profile.DefaultResolution != "" {
				resolution = profile.DefaultResolution
			}
			landscape, portrait := "1280x720", "720x1280"
			if resolution == VideoBillingResolution1080P {
				landscape, portrait = "1920x1080", "1080x1920"
			}
			switch req.AspectRatio {
			case "", "16:9":
				payload["size"] = landscape
			case "9:16":
				payload["size"] = portrait
			default:
				return errors.New("this video model supports only 16:9 or 9:16")
			}
		}
	}
	return nil
}

func (p *OpenAIVideoProvider) requireBaseURL(rt *VideoRuntime) (string, error) {
	if rt == nil || rt.Account == nil {
		return "", errors.New("video runtime is not initialized")
	}
	base := strings.TrimRight(strings.TrimSpace(rt.BaseURL), "/")
	if base == "" {
		return "", errors.New("openai_video protocol requires a custom base_url on the account")
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return "", errors.New("account base_url must start with http:// or https://")
	}
	return strings.TrimSuffix(base, "/v1"), nil
}

// parseOpenAIVideoStatus 把兼容上游的状态响应映射成统一状态。
//
// 完成态允许没有 URL：这是 OpenAI Videos 协议的正常形态（视频在 /content
// 端点后面），由 Query 负责补齐取流地址。只有既没 URL 又没任务 id 的情况
// 才由调用方判为失败。
func parseOpenAIVideoStatus(body []byte) VideoProgress {
	status := strings.ToLower(gjsonString(body, "status"))
	if status == "" {
		status = strings.ToLower(gjsonString(body, "data.status"))
	}

	switch status {
	case "pending", "queued", "running", "processing", "in_progress", "submitted":
		progress := int(gjson.GetBytes(body, "progress").Int())
		if progress < 0 {
			progress = 0
		}
		if progress > 99 {
			progress = 99
		}
		return VideoProgress{Status: VideoTaskProcessing, Progress: progress, Raw: body}

	case "done", "completed", "succeeded", "success":
		videoURL := firstNonEmptyValue(
			gjsonString(body, "video.url"),
			gjsonString(body, "data.video.url"),
			gjsonString(body, "output.url"),
			gjsonString(body, "url"),
		)
		return VideoProgress{
			Status: VideoTaskSucceeded, Progress: 100, Raw: body,
			Result: &VideoResult{
				UpstreamURL: videoURL,
				ContentType: "video/mp4",
				DurationSec: int(firstNonZeroInt(
					int(gjson.GetBytes(body, "video.duration").Int()),
					int(gjson.GetBytes(body, "duration").Int()),
				)),
				Resolution: normalizeVideoTaskResolution(firstNonEmptyValue(
					gjsonString(body, "video.resolution"),
					gjsonString(body, "resolution"),
				)),
			},
		}

	case "failed", "error", "failure":
		return VideoProgress{
			Status: VideoTaskFailed, Raw: body,
			Error: &VideoError{
				Code: firstNonEmptyValue(
					gjsonString(body, "error.code"),
					gjsonString(body, "code"),
					"upstream_failed",
				),
				Message: firstNonEmptyValue(
					gjsonString(body, "error.message"),
					gjsonString(body, "message"),
					"video generation failed",
				),
			},
		}

	case "expired":
		return VideoProgress{Status: VideoTaskExpired, Raw: body}

	case "canceled", "cancelled":
		return VideoProgress{Status: VideoTaskCanceled, Raw: body}
	}

	return VideoProgress{Status: VideoTaskProcessing, Raw: body}
}

func firstNonZeroInt(values ...int) int {
	for _, v := range values {
		if v > 0 {
			return v
		}
	}
	return 0
}
