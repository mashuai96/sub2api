package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/tidwall/gjson"
)

// 视频任务状态。对外统一枚举，不复用任何厂商的 pending/done 命名，
// 避免客户端被单一上游的语义绑定。
type VideoTaskStatus string

const (
	VideoTaskQueued     VideoTaskStatus = "queued"
	VideoTaskProcessing VideoTaskStatus = "processing"
	VideoTaskSucceeded  VideoTaskStatus = "succeeded"
	VideoTaskFailed     VideoTaskStatus = "failed"
	VideoTaskExpired    VideoTaskStatus = "expired"
	VideoTaskCanceled   VideoTaskStatus = "canceled"
)

// IsTerminal 报告状态是否已终结（终态不再查询上游）。
func (s VideoTaskStatus) IsTerminal() bool {
	switch s {
	case VideoTaskSucceeded, VideoTaskFailed, VideoTaskExpired, VideoTaskCanceled:
		return true
	}
	return false
}

func (s VideoTaskStatus) IsValid() bool {
	switch s {
	case VideoTaskQueued, VideoTaskProcessing, VideoTaskSucceeded,
		VideoTaskFailed, VideoTaskExpired, VideoTaskCanceled:
		return true
	}
	return false
}

// 视频计费模式。与 BillingMode 区分：BillingMode 描述"这一行是视频用量"，
// VideoPricingMode 描述"按什么口径算钱"。
type VideoPricingMode string

const (
	VideoPricingPerSecond  VideoPricingMode = "per_second"
	VideoPricingPerRequest VideoPricingMode = "per_request"
)

// NormalizeVideoPricingMode 归一化计费模式，未知值回落到按秒（历史行为）。
func NormalizeVideoPricingMode(mode string) VideoPricingMode {
	if VideoPricingMode(strings.TrimSpace(mode)) == VideoPricingPerRequest {
		return VideoPricingPerRequest
	}
	return VideoPricingPerSecond
}

// VideoRequest 是网关归一化后的请求，与厂商协议无关。
// provider 负责把它翻译成自家协议的字段。
type VideoRequest struct {
	InputTrace      []VideoFieldChange `json:"-"`
	Model           string             `json:"model"`
	Prompt          string             `json:"prompt"`
	DurationSec     int                `json:"duration"`
	Resolution      string             `json:"resolution"`
	Size            string             `json:"size,omitempty"`
	Quality         string             `json:"quality,omitempty"`
	AspectRatio     string             `json:"aspect_ratio,omitempty"`
	ImageURL        string             `json:"image,omitempty"`
	LastFrameURL    string             `json:"last_frame,omitempty"`
	ReferenceURLs   []string           `json:"reference_images,omitempty"`
	ReferenceVideos []string           `json:"reference_videos,omitempty"`
	ReferenceAudio  []string           `json:"reference_audio,omitempty"`
	GenerateAudio   *bool              `json:"generate_audio,omitempty"`
	Watermark       *bool              `json:"watermark,omitempty"`
	ReasoningEffort string             `json:"reasoning_effort,omitempty"`
	Mode            string             `json:"mode,omitempty"`
	NegativePrompt  string             `json:"negative_prompt,omitempty"`
	Seed            *int64             `json:"seed,omitempty"`
	Extra           map[string]any     `json:"extra,omitempty"`
	// ResolutionExplicit 标记 resolution 来自客户端而非计费兜底。
	//
	// Billing-only defaults are not forwarded unless the model profile explicitly
	// defines the corresponding upstream geometry encoding.
	ResolutionExplicit bool `json:"resolution_explicit,omitempty"`
}

// VideoError 是归一化后的失败原因。
type VideoError struct {
	Code           string `json:"code"`
	Message        string `json:"message"`
	UpstreamStatus int    `json:"upstream_status,omitempty"`
	UpstreamCode   string `json:"upstream_code,omitempty"`
	Hint           string `json:"hint,omitempty"`
}

// VideoResult 是归一化后的产物。
//
// UpstreamURL 只在网关内部流转：VideoResultUploader 用它下载，
// 下载成功后立刻清空，绝不写入任务结果或返回给客户端。
type VideoResult struct {
	UpstreamURL string `json:"-"`
	// UpstreamHeaders 是下载 UpstreamURL 时必须携带的请求头。
	//
	// OpenAI Videos 协议的 /v1/videos/{id}/content 端点要求 Bearer 鉴权，
	// 而转存器用的是不带凭证的裸下载客户端，所以凭证必须由 provider
	// 在这里一并交出去。只在网关内部流转：不序列化、不落库、不返回客户端。
	UpstreamHeaders  map[string]string `json:"-"`
	URL              string            `json:"url,omitempty"`
	ContentType      string            `json:"content_type,omitempty"`
	DurationSec      int               `json:"duration_seconds"`
	Resolution       string            `json:"resolution,omitempty"`
	ResolutionSource string            `json:"resolution_source,omitempty"`
	Quality          string            `json:"quality,omitempty"`
	// Moderated 表示上游以内容审核为由拦截，但可能仍然计费。
	// 这类结果没有视频可交付，但必须照常结算，否则会亏。
	Moderated bool `json:"moderated,omitempty"`
}

// VideoProgress 是 provider 归一化后的中间态。
type VideoProgress struct {
	Status   VideoTaskStatus
	Progress int
	Result   *VideoResult
	Error    *VideoError
	// Raw 是上游原始响应，落库用于排查。不返回给客户端。
	Raw json.RawMessage
}

// VideoCapability 声明 provider 支持的档位与能力，供提交前校验，
// 避免"提交成功但无法定价"或"上游根本不支持该分辨率"。
type VideoCapability struct {
	Resolutions        []string
	MinDurationSec     int
	MaxDurationSec     int
	DefaultDurationSec int
	SupportsEdit       bool
	SupportsExtension  bool
	// BillsOnModeration 为 true 表示被审核拦截的请求上游仍会收费，
	// 网关必须映射成 succeeded + moderated 并照常结算。
	BillsOnModeration bool
}

// SupportsResolution 报告是否支持该分辨率档位。
//
// 必须用 Lookup 而不是 OrDefault：未知档位（如 "4k"、拼错的 "1080i"）
// 若被静默折算成 480p，会在这里误判为"支持"，然后按 480p 计费交付 4K 请求，
// 造成计费与交付不一致。校验路径宁可拒绝。
func (c VideoCapability) SupportsResolution(resolution string) bool {
	normalized, ok := LookupVideoBillingResolution(resolution)
	if !ok {
		return false
	}
	for _, r := range c.Resolutions {
		if NormalizeVideoBillingResolutionOrDefault(r) == normalized {
			return true
		}
	}
	return false
}

// NormalizeDuration 把请求时长收敛到 provider 允许的区间。
func (c VideoCapability) NormalizeDuration(seconds int) int {
	minSec, maxSec := c.MinDurationSec, c.MaxDurationSec
	if minSec <= 0 {
		minSec = VideoBillingMinDurationSeconds
	}
	if maxSec <= 0 {
		maxSec = VideoBillingMaxDurationSeconds
	}
	if seconds <= 0 {
		if c.DefaultDurationSec > 0 {
			return c.DefaultDurationSec
		}
		return VideoBillingDefaultDurationSeconds
	}
	if seconds < minSec {
		return minSec
	}
	if seconds > maxSec {
		return maxSec
	}
	return seconds
}

// VideoRuntime 由网关注入。provider 只负责"怎么发请求"，
// 不碰调度、计费、存储。
type VideoRuntime struct {
	Account    *Account
	Credential string
	BaseURL    string
	ProxyURL   string
	// Upstream 复用网关已有的连接池、代理与 TLS 指纹能力。
	Upstream HTTPUpstream
}

// VideoProvider 是一个协议适配器。新增上游 = 新增一个实现 + 注册。
//
// 实现约束：
//   - Submit 只在"上游明确拒绝"时返回错误。超时/网络未知必须返回错误但
//     由调用方决定不重试（因为上游可能已经接单并计费）。
//   - Query 返回 processing 时不得携带 Error。
//   - 任何情况下都不得把上游 URL 写进 VideoResult.URL（那是转存后的地址）。
type VideoProvider interface {
	Name() string
	Submit(ctx context.Context, rt *VideoRuntime, req VideoRequest) (providerTaskID string, raw json.RawMessage, err error)
	Query(ctx context.Context, rt *VideoRuntime, providerTaskID string) (VideoProgress, error)
	Capability() VideoCapability
}

// 视频协议标识（存于 account.credentials.video_protocol）。
const (
	VideoProtocolGrok        = "grok_video"
	VideoProtocolOpenAIVideo = "openai_video"
	VideoProtocolSeedanceArk = "seedance_ark"
)

var (
	videoProvidersMu sync.RWMutex
	videoProviders   = map[string]VideoProvider{}
)

// EnsureDefaultVideoProviders 注册内置协议适配器。重复调用是幂等的。
// 由 NewVideoTaskService 在装配阶段调用，避免依赖包级 init 顺序。
func EnsureDefaultVideoProviders(cfg *config.Config) {
	videoProvidersMu.Lock()
	defer videoProvidersMu.Unlock()
	if _, ok := videoProviders[VideoProtocolWan]; !ok {
		videoProviders[VideoProtocolWan] = &WanVideoProvider{}
	}
	if _, ok := videoProviders[VideoProtocolMiniMax]; !ok {
		videoProviders[VideoProtocolMiniMax] = &MiniMaxVideoProvider{}
	}
	if _, ok := videoProviders[VideoProtocolJSON]; !ok {
		videoProviders[VideoProtocolJSON] = &JSONVideoProvider{}
	}
	if _, ok := videoProviders[VideoProtocolGrok]; !ok {
		videoProviders[VideoProtocolGrok] = NewGrokVideoProvider(cfg)
	}
	if _, ok := videoProviders[VideoProtocolOpenAIVideo]; !ok {
		videoProviders[VideoProtocolOpenAIVideo] = NewOpenAIVideoProvider()
	}
	if _, ok := videoProviders[VideoProtocolSeedanceArk]; !ok {
		videoProviders[VideoProtocolSeedanceArk] = NewSeedanceVideoProvider(cfg)
	}
}

// RegisterVideoProvider 注册一个协议适配器。重复注册会 panic，
// 让接线错误在启动期暴露而不是运行期静默覆盖。
func RegisterVideoProvider(p VideoProvider) {
	if p == nil {
		panic("service: RegisterVideoProvider called with nil provider")
	}
	name := strings.TrimSpace(p.Name())
	if name == "" {
		panic("service: RegisterVideoProvider called with empty name")
	}
	videoProvidersMu.Lock()
	defer videoProvidersMu.Unlock()
	if _, exists := videoProviders[name]; exists {
		panic("service: duplicate video provider " + name)
	}
	videoProviders[name] = p
}

// LookupVideoProvider 按协议名取适配器。
func LookupVideoProvider(protocol string) (VideoProvider, bool) {
	videoProvidersMu.RLock()
	defer videoProvidersMu.RUnlock()
	p, ok := videoProviders[strings.TrimSpace(protocol)]
	return p, ok
}

// VideoProviderNames 返回已注册的协议名，供后台下拉框使用。
func VideoProviderNames() []string {
	videoProvidersMu.RLock()
	defer videoProvidersMu.RUnlock()
	out := make([]string, 0, len(videoProviders))
	for name := range videoProviders {
		out = append(out, name)
	}
	return out
}

var (
	// ErrVideoProviderNotFound 表示账号声明的协议没有对应实现。
	ErrVideoProviderNotFound = errors.New("video provider not registered")
	// ErrVideoResolutionUnsupported 表示 provider 不支持请求的分辨率。
	ErrVideoResolutionUnsupported = errors.New("resolution not supported by this model")
)

// ValidateVideoRequest 在提交前用 provider 能力校验请求，
// 把"提交成功但无法定价/上游不支持"挡在扣费之前。
func ValidateVideoRequest(cap VideoCapability, req VideoRequest) error {
	if strings.TrimSpace(req.Model) == "" {
		return errors.New("model is required")
	}
	if strings.TrimSpace(req.Prompt) == "" && strings.TrimSpace(req.ImageURL) == "" {
		return errors.New("prompt or image is required")
	}
	if len(cap.Resolutions) > 0 && !cap.SupportsResolution(req.Resolution) {
		return videoParameterError(req.Model, "resolution", req.Resolution, cap.Resolutions,
			fmt.Sprintf("resolution not supported by model %q: received %q; supported resolutions: %s", req.Model, req.Resolution, strings.Join(cap.Resolutions, ", ")), ErrVideoResolutionUnsupported)
	}
	minSec, maxSec := cap.MinDurationSec, cap.MaxDurationSec
	if minSec > 0 && req.DurationSec > 0 && req.DurationSec < minSec {
		return videoParameterError(req.Model, "seconds", req.DurationSec, map[string]any{"min": minSec, "max": maxSec, "unit": "seconds"},
			fmt.Sprintf("duration must be >= %d seconds for model %q; received %d; supported range: %d-%d seconds", minSec, req.Model, req.DurationSec, minSec, maxSec), nil)
	}
	if maxSec > 0 && req.DurationSec > maxSec {
		return videoParameterError(req.Model, "seconds", req.DurationSec, map[string]any{"min": minSec, "max": maxSec, "unit": "seconds"},
			fmt.Sprintf("duration must be <= %d seconds for model %q; received %d; supported range: %d-%d seconds", maxSec, req.Model, req.DurationSec, minSec, maxSec), nil)
	}
	return nil
}

// firstNonEmptyValue 返回第一个非空字符串，供各 provider 复用。
func firstNonEmptyValue(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// gjsonString 读一个字符串字段并去除首尾空白。
func gjsonString(body []byte, path string) string {
	return strings.TrimSpace(gjson.GetBytes(body, path).String())
}
