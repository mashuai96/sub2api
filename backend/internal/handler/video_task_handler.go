package handler

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// VideoTaskHandler 提供统一的异步视频生成接口。
//
// Creation, polling, listing and content delivery share durable task ownership.
type VideoTaskHandler struct {
	tasks  *service.VideoTaskService
	openAI *OpenAIGatewayHandler
	worker *service.VideoTaskWorker
}

func NewVideoTaskHandler(tasks *service.VideoTaskService, openAI *OpenAIGatewayHandler, runWorker ...bool) *VideoTaskHandler {
	h := &VideoTaskHandler{tasks: tasks, openAI: openAI}
	if openAI != nil && (len(runWorker) == 0 || runWorker[0]) {
		h.worker = service.StartVideoTaskWorker(tasks, func(ctx context.Context, settlement *service.VideoSettlement) error {
			return h.settleContext(ctx, nil, settlement)
		})
	}
	return h
}

func (h *VideoTaskHandler) Stop() {
	if h != nil {
		h.worker.Stop()
	}
}

func (h *VideoTaskHandler) Tasks() *service.VideoTaskService {
	return h.tasks
}

func (h *VideoTaskHandler) available() bool {
	return h != nil && h.tasks != nil && h.openAI != nil && h.tasks.Enabled()
}

// Submit 提交异步视频任务。
func (h *VideoTaskHandler) Submit(c *gin.Context) {
	if !h.available() {
		// 对象存储是硬前提：没有它无法满足"不透传上游地址"，
		// 所以在提交阶段就拒绝，而不是等生成完才发现存不了。
		videoTaskError(c, service.ErrVideoStorageUnavailable)
		return
	}
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil || apiKey.UserID <= 0 || apiKey.ID <= 0 {
		h.openAI.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		h.openAI.errorResponse(c, http.StatusInternalServerError, "api_error", "User context not found")
		return
	}
	reqLog := requestLogger(c, "handler.video_task.submit",
		zap.Int64("user_id", subject.UserID),
		zap.Int64("api_key_id", apiKey.ID),
		zap.Any("group_id", apiKey.GroupID))

	// OpenAI Videos 允许两种提交体：JSON，或 multipart 直传本地参考图
	// （input_reference=@file）。两条路解析成同一个归一化请求。
	var (
		req  service.VideoRequest
		body []byte
		err  error
	)
	if strings.HasPrefix(strings.ToLower(c.ContentType()), "multipart/form-data") {
		req, body, err = parseVideoTaskMultipart(c)
	} else {
		body, err = pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
		switch {
		case err != nil:
			// 交给下面的统一错误处理（含 body 超限）
		case len(body) == 0:
			err = errors.New("request body is empty")
		default:
			req, err = parseVideoTaskRequest(body)
		}
	}
	if err != nil {
		if maxErr, ok := extractMaxBytesError(err); ok {
			h.openAI.errorResponse(c, http.StatusRequestEntityTooLarge, "invalid_request_error", buildBodyTooLargeMessage(maxErr.Limit))
			return
		}
		var parameter *service.VideoParameterError
		if errors.As(err, &parameter) {
			videoTaskError(c, infraerrors.New(http.StatusBadRequest, "INVALID_VIDEO_REQUEST", err.Error()).WithCause(err))
		} else {
			h.openAI.errorResponse(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		}
		return
	}
	reqLog = reqLog.With(zap.String("model", req.Model), zap.String("resolution", req.Resolution))

	// 内容审核：视频的 prompt 是用户自由输入，与生图同一套审核口径。
	// 审核放在提交上游之前，避免先花钱再拒。
	if decision := h.openAI.checkSecurityAudit(c, reqLog, apiKey, subject,
		service.ContentModerationProtocolOpenAIImages, req.Model, body); decision != nil && !decision.AllowNextStage {
		h.openAI.openAISecurityAuditError(c, decision)
		return
	}

	// 幂等：同一个 Idempotency-Key 直接回放已有任务，不重复提交上游。
	idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	owner := service.VideoTaskOwner{UserID: apiKey.UserID, APIKeyID: apiKey.ID}
	if idempotencyKey != "" {
		if existing, findErr := h.tasks.FindByIdempotencyKey(c.Request.Context(), owner, idempotencyKey); findErr == nil && existing != nil {
			var previous service.VideoRequest
			_ = json.Unmarshal(existing.RequestPayload, &previous)
			compared := req
			// Older tasks did not persist this internal flag. Keep their idempotency
			// replay compatible without changing any submitted geometry values.
			var previousFields map[string]json.RawMessage
			_ = json.Unmarshal(existing.RequestPayload, &previousFields)
			if _, present := previousFields["resolution_explicit"]; !present {
				compared.ResolutionExplicit = previous.ResolutionExplicit
			}
			a, _ := json.Marshal(previous)
			b, _ := json.Marshal(compared)
			if string(a) != string(b) {
				videoTaskError(c, service.ErrVideoIdempotencyConflict)
				return
			}
			c.Header("Location", "/v1/videos/tasks/"+existing.TaskID)
			c.JSON(http.StatusAccepted, videoPublicView(c, h.tasks.View(existing)))
			return
		}
	}
	subscription, _ := middleware2.GetSubscriptionFromContext(c)
	if h.openAI.billingCacheService != nil {
		if err := h.openAI.billingCacheService.CheckBillingEligibility(c.Request.Context(), apiKey.User, apiKey, apiKey.Group, subscription, service.QuotaPlatform(c.Request.Context(), apiKey)); err != nil {
			videoTaskError(c, err)
			return
		}
	}

	// 选账号：复用 OpenAI 网关的调度器（负载感知、优先级、灰度、failover），
	// 只是把能力要求换成 video_generation。
	platform := ""
	if apiKey.Group != nil {
		platform = apiKey.Group.Platform
	}
	if platform == "" {
		h.openAI.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "API key is not bound to a group")
		return
	}
	if platform == service.PlatformComposite {
		// composite 分组需要按模型解析目标平台；一期先要求显式平台分组，
		// 避免在视频链路上引入未验证的路由歧义。
		h.openAI.errorResponse(c, http.StatusBadRequest, "invalid_request_error",
			"composite groups are not supported for async video tasks yet")
		return
	}

	selection, err := h.openAI.gatewayService.SelectVideoAccount(c.Request.Context(), apiKey.GroupID, platform, req, h.tasks)
	if err != nil || selection == nil || selection.Account == nil {
		var parameter *service.VideoParameterError
		if errors.As(err, &parameter) {
			videoTaskError(c, err)
			return
		}
		if err != nil && infraerrors.Code(err) == http.StatusBadRequest {
			videoTaskError(c, err)
			return
		}
		reqLog.Warn("video_task.select_account_failed", zap.Error(err))
		h.openAI.errorResponse(c, http.StatusServiceUnavailable, "api_error", "No available accounts for video generation")
		return
	}
	account := selection.Account
	if selection.ReleaseFunc != nil {
		// 提交是短请求，不长期占用并发槽；拿到账号后立刻释放，
		// 真正的并发压力由"在途任务配额"控制。
		selection.ReleaseFunc()
	}

	protocol := account.VideoProtocol()
	if protocol == "" {
		h.openAI.errorResponse(c, http.StatusServiceUnavailable, "api_error",
			"selected account has no video_protocol configured")
		return
	}

	snapshot := &service.VideoBillingSnapshot{Group: apiKey.Group, RateMultiplier: 1, AccountRateMultiplier: account.BillingRateMultiplier(),
		Quota: apiKey.Quota, RateLimit5h: apiKey.RateLimit5h, RateLimit1d: apiKey.RateLimit1d, RateLimit7d: apiKey.RateLimit7d,
		UserAgent: c.GetHeader("User-Agent"), IPAddress: ip.GetClientIP(c), QuotaPlatform: service.QuotaPlatform(c.Request.Context(), apiKey), ReserveBalance: true}
	if apiKey.Group != nil && apiKey.GroupID != nil {
		snapshot.RateMultiplier = h.openAI.gatewayService.ResolveUserGroupRateMultiplier(c.Request.Context(), apiKey.UserID, *apiKey.GroupID, apiKey.Group.RateMultiplier)
	}
	snapshot.RateMultiplier *= account.UserGroupRateMultiplier()
	if subscription != nil && apiKey.Group != nil && apiKey.Group.IsSubscriptionType() {
		snapshot.SubscriptionID = &subscription.ID
		snapshot.ReserveBalance = false
	}
	task, err := h.tasks.Create(c.Request.Context(), service.CreateInput{
		BillingSnapshot: snapshot,
		UserID:          apiKey.UserID,
		APIKeyID:        apiKey.ID,
		GroupID:         apiKey.GroupID,
		Account:         account,
		Protocol:        protocol,
		Request:         req,
		IdempotencyKey:  idempotencyKey,
		Normalization:   service.VideoNormalizationTrace(body, req),
		RequestID:       c.Writer.Header().Get("X-Request-ID"),
	})
	if h.openAI.billingCacheService != nil {
		_ = h.openAI.billingCacheService.InvalidateUserBalance(context.WithoutCancel(c.Request.Context()), apiKey.UserID)
	}
	if err != nil {
		videoTaskError(c, err)
		return
	}

	reqLog.Info("video_task.created",
		zap.String("task_id", task.TaskID),
		zap.Int64("account_id", account.ID),
		zap.String("protocol", protocol))

	c.Header("Cache-Control", "no-store")
	c.Header("Location", "/v1/videos/tasks/"+task.TaskID)
	c.Header("Retry-After", "5")
	c.JSON(http.StatusAccepted, videoPublicView(c, h.tasks.View(task)))
}

// Get 查询任务并按需推进（懒轮询）。
func (h *VideoTaskHandler) Get(c *gin.Context) {
	if !h.available() {
		videoTaskError(c, service.ErrVideoStorageUnavailable)
		return
	}
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil || apiKey.UserID <= 0 || apiKey.ID <= 0 {
		h.openAI.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	owner := service.VideoTaskOwner{UserID: apiKey.UserID, APIKeyID: apiKey.ID}

	outcome, err := h.tasks.Get(c.Request.Context(), owner, videoTaskIDParam(c))
	if err != nil {
		videoTaskError(c, err)
		return
	}

	// The billing repository commits usage, charge and completion atomically.
	if outcome.Settlement != nil {
		if settleErr := h.settleAndComplete(c, apiKey, outcome.Settlement); settleErr != nil {
			h.openAI.errorResponse(c, http.StatusBadGateway, "api_error", "failed to record video usage")
			return
		}
		outcome.View = h.tasks.View(outcome.Settlement.Task)
	}

	c.Header("Cache-Control", "no-store")
	if outcome.View != nil && outcome.View.Status == service.OpenAIVideoStatusInProgress {
		c.Header("Retry-After", "5")
	}
	c.JSON(http.StatusOK, videoPublicView(c, outcome.View))
}

// settleAndComplete 完成记账与落库，失败时释放结算权。
//
// Always release this worker's lease. SQL dedup and atomic completion prevent
// repeated billing; an expired/stale worker cannot clear another worker's lease.
func (h *VideoTaskHandler) settleAndComplete(c *gin.Context, apiKey *service.APIKey, settlement *service.VideoSettlement) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 30*time.Second)
	defer cancel()
	defer h.tasks.ReleaseSettlementClaim(ctx, settlement.Task)
	if settleErr := h.settleContext(ctx, apiKey, settlement); settleErr != nil {
		return settleErr
	}
	if completeErr := h.tasks.CompleteWithSettlement(ctx, settlement); completeErr != nil {
		requestLogger(c, "handler.video_task.complete_failed").Warn(
			"video_task.complete_failed",
			zap.String("task_id", settlement.Task.TaskID),
			zap.Error(completeErr))
		return completeErr
	}
	return nil
}

// Content 下载已转存的视频。跳转目标是自有对象存储地址，不是上游地址。
func (h *VideoTaskHandler) Content(c *gin.Context) {
	if !h.available() {
		videoTaskError(c, service.ErrVideoStorageUnavailable)
		return
	}
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		h.openAI.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	owner := service.VideoTaskOwner{UserID: apiKey.UserID, APIKeyID: apiKey.ID}

	outcome, err := h.tasks.Get(c.Request.Context(), owner, videoTaskIDParam(c))
	if err != nil {
		videoTaskError(c, err)
		return
	}
	// 结算走与 Get 相同的安全流程。注意绝不能在这里无条件释放结算权：
	// 记账成功后释放会让下一次轮询再次抢到 claim 并重复扣费。
	if outcome.Settlement != nil {
		if settleErr := h.settleAndComplete(c, apiKey, outcome.Settlement); settleErr != nil {
			h.openAI.errorResponse(c, http.StatusBadGateway, "api_error", "video is not ready")
			return
		}
		outcome.View = h.tasks.View(outcome.Settlement.Task)
	}
	if outcome.View == nil || outcome.View.Video == nil || strings.TrimSpace(outcome.View.Video.URL) == "" {
		h.openAI.errorResponse(c, http.StatusNotFound, "not_found_error", "video is not ready")
		return
	}
	url, err := h.tasks.DownloadURL(c.Request.Context(), owner, videoTaskIDParam(c))
	if err != nil {
		videoTaskError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, url)
}

// settle 用现有的用量记账链路写 usage_logs 并扣费。
//
// 金额已经在 VideoTaskService 里按分组的按秒/按次配置算好，
// 这里通过 VideoCostOverride 直接透传，避免二次定价。
func (h *VideoTaskHandler) settleContext(ctx context.Context, apiKey *service.APIKey, settlement *service.VideoSettlement) error {
	task := settlement.Task
	if apiKey == nil && h.openAI.apiKeyService != nil {
		apiKey, _ = h.openAI.apiKeyService.GetByID(ctx, task.APIKeyID)
	}
	if apiKey == nil {
		apiKey = &service.APIKey{ID: task.APIKeyID, UserID: task.UserID, User: &service.User{ID: task.UserID}}
	}
	key := *apiKey
	if key.User == nil {
		key.User = &service.User{ID: task.UserID}
	}
	var subscription *service.UserSubscription
	var rate *float64
	account := *settlement.Account
	userAgent, ipAddress, quotaPlatform := "", "", ""
	if snap := task.BillingSnapshot; snap != nil {
		key.GroupID, key.Group = task.GroupID, snap.Group
		key.Quota, key.RateLimit5h, key.RateLimit1d, key.RateLimit7d = snap.Quota, snap.RateLimit5h, snap.RateLimit1d, snap.RateLimit7d
		rate = &snap.RateMultiplier
		account.RateMultiplier = &snap.AccountRateMultiplier
		if snap.SubscriptionID != nil {
			subscription = &service.UserSubscription{ID: *snap.SubscriptionID, UserID: task.UserID}
		}
		userAgent, ipAddress, quotaPlatform = snap.UserAgent, snap.IPAddress, snap.QuotaPlatform
	}
	result := &service.OpenAIForwardResult{RequestID: task.TaskID, ResponseID: task.TaskID, Model: task.Model, BillingModel: task.Model, UpstreamModel: task.UpstreamModel,
		VideoCount: 1, VideoResolution: settlement.Completion.Resolution, VideoDurationSeconds: settlement.Completion.DurationSeconds,
		VideoCostOverride: settlement.Cost, VideoRateMultiplierOverride: rate, BillingTierOverride: string(settlement.Completion.PricingMode)}
	// 总耗时 = 任务创建到结算（即上游完成被检测到）的真实墙钟时间，
	// 否则 usage_logs.duration_ms 恒为 0，前端“总耗时”列显示错误。
	if !task.CreatedAt.IsZero() {
		result.Duration = time.Since(task.CreatedAt)
	}
	var submitted service.VideoRequest
	_ = json.Unmarshal(task.RequestPayload, &submitted)
	result.VideoQuality = submitted.Quality
	return h.openAI.gatewayService.RecordUsage(ctx, &service.OpenAIRecordUsageInput{
		Result: result, APIKey: &key, User: key.User, Account: &account, Subscription: subscription,
		InboundEndpoint: "/v1/videos/tasks", UpstreamEndpoint: task.Protocol, UserAgent: userAgent, IPAddress: ipAddress,
		APIKeyService: h.openAI.apiKeyService, QuotaPlatform: quotaPlatform, PricingAt: task.CreatedAt,
		RequestPayloadHash: service.HashUsageRequestPayload(task.RequestPayload), VideoTaskID: task.TaskID, VideoBillingSnapshot: task.BillingSnapshot,
	})
}

// openAIVideoRequestBody 是 OpenAI Videos 协议的提交体。
//
// 与 service.VideoRequest 的差别只在字段名：协议用 seconds / input_reference /
// images / size，内部结构用 duration / image / reference_images。
// seconds 保留 RawMessage 是因为协议允许字符串和整数两种写法。
type openAIVideoRequestBody struct {
	Model           string          `json:"model"`
	Prompt          string          `json:"prompt"`
	Seconds         json.RawMessage `json:"seconds"`
	Duration        json.RawMessage `json:"duration"`
	Resolution      string          `json:"resolution"`
	Size            string          `json:"size"`
	AspectRatio     string          `json:"aspect_ratio"`
	Mode            string          `json:"mode"`
	Watermark       *bool           `json:"watermark"`
	ReasoningEffort string          `json:"reasoning_effort"`
	InputReference  json.RawMessage `json:"input_reference"`
	Image           string          `json:"image"`
	Images          []string        `json:"images"`
	ReferenceImages []string        `json:"reference_images"`
	ReferenceVideos []string        `json:"reference_videos"`
	ReferenceAudio  []string        `json:"reference_audio"`
	GenerateAudio   *bool           `json:"generate_audio"`
	LastFrame       string          `json:"last_frame"`
	NegativePrompt  string          `json:"negative_prompt"`
	Quality         string          `json:"quality"`
	Seed            *int64          `json:"seed"`
	Extra           map[string]any  `json:"extra"`
}

const (
	// videoMultipartMemoryLimit 是 multipart 表单内存解析上限，超出部分
	// 由 net/http 落到临时文件，不影响大图上传。
	videoMultipartMemoryLimit = 32 << 20
	// videoMultipartMaxReferenceBytes 限制单张参考图大小（base64 后约 +33%）。
	videoMultipartMaxReferenceBytes = 20 << 20
)

// parseVideoTaskRequest 解析视频提交请求体。
//
// 同时接受 OpenAI Videos 协议字段（seconds / input_reference / images / size）
// 与内部旧字段（duration / image / reference_images），协议字段优先。
func parseVideoTaskRequest(body []byte) (service.VideoRequest, error) {
	var err error
	body, err = normalizeVideoInput(body)
	if err != nil {
		return service.VideoRequest{}, err
	}
	var raw openAIVideoRequestBody
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&raw); err != nil {
		return service.VideoRequest{}, fmt.Errorf("invalid video task schema: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return service.VideoRequest{}, errors.New("request must contain one JSON object")
	}
	req := service.VideoRequest{
		Model:           strings.TrimSpace(raw.Model),
		Prompt:          strings.TrimSpace(raw.Prompt),
		Size:            strings.TrimSpace(raw.Size),
		AspectRatio:     strings.TrimSpace(raw.AspectRatio),
		Quality:         strings.TrimSpace(raw.Quality),
		NegativePrompt:  strings.TrimSpace(raw.NegativePrompt),
		LastFrameURL:    strings.TrimSpace(raw.LastFrame),
		Seed:            raw.Seed,
		Extra:           raw.Extra,
		ReferenceVideos: raw.ReferenceVideos,
		ReferenceAudio:  raw.ReferenceAudio,
		GenerateAudio:   raw.GenerateAudio,
		Watermark:       raw.Watermark,
		ReasoningEffort: raw.ReasoningEffort,
	}
	req.DurationSec, err = parseVideoDuration(raw.Seconds, raw.Duration)
	if err != nil {
		return req, err
	}
	if len(raw.InputReference) > 0 {
		var reference string
		if err := json.Unmarshal(raw.InputReference, &reference); err != nil || string(raw.InputReference) == "null" {
			return req, errors.New("input_reference must be a URL or data URL string")
		}
		req.ImageURL = strings.TrimSpace(reference)
	}
	if req.ImageURL != "" && raw.Image != "" && req.ImageURL != strings.TrimSpace(raw.Image) {
		return req, errors.New("input_reference and image disagree")
	}
	if len(raw.Images) > 0 && len(raw.ReferenceImages) > 0 {
		return req, errors.New("use images or reference_images, not both")
	}
	req.ImageURL = firstNonEmptyString(req.ImageURL, raw.Image)
	if len(raw.Images) > 0 {
		req.ReferenceURLs = raw.Images
	} else {
		req.ReferenceURLs = raw.ReferenceImages
	}
	applyVideoGeometry(&req, raw.Resolution)
	if err := applyVideoMode(&req, raw.Mode); err != nil {
		return req, err
	}
	return finalizeVideoRequest(req)
}

// parseVideoTaskMultipart 解析 multipart/form-data 提交体。
//
// 返回的 body 是归一化后的 JSON，供内容审核链路使用（审核要看到 prompt 原文）。
func parseVideoTaskMultipart(c *gin.Context) (service.VideoRequest, []byte, error) {
	if err := c.Request.ParseMultipartForm(videoMultipartMemoryLimit); err != nil {
		return service.VideoRequest{}, nil, fmt.Errorf("invalid multipart form data: %w", err)
	}
	form := c.Request.MultipartForm
	defer form.RemoveAll()
	fields := map[string]json.RawMessage{}
	for key, values := range form.Value {
		canonical := canonicalVideoField(key)
		if !videoInputFields[canonical] {
			return service.VideoRequest{}, nil, fmt.Errorf("unsupported video field %s", key)
		}
		if len(values) == 0 {
			continue
		}
		if !videoArrayField(key) && len(values) != 1 {
			return service.VideoRequest{}, nil, fmt.Errorf("duplicate video field %s", key)
		}
		if videoArrayField(key) {
			entries := []json.RawMessage{}
			for _, value := range values {
				value = strings.TrimSpace(value)
				if strings.HasPrefix(value, "[") {
					var array []json.RawMessage
					if err := json.Unmarshal([]byte(value), &array); err != nil {
						return service.VideoRequest{}, nil, fmt.Errorf("invalid %s array", key)
					}
					entries = append(entries, array...)
				} else if strings.HasPrefix(value, "{") {
					entries = append(entries, json.RawMessage(value))
				} else {
					b, _ := json.Marshal(value)
					entries = append(entries, b)
				}
			}
			fields[key], _ = json.Marshal(entries)
		} else {
			value := strings.TrimSpace(values[0])
			switch canonical {
			case "extra", "seed", "watermark", "generate_audio":
				if !json.Valid([]byte(value)) {
					return service.VideoRequest{}, nil, fmt.Errorf("invalid %s value", key)
				}
				fields[key] = json.RawMessage(value)
			case "input_reference", "image", "last_frame":
				if strings.HasPrefix(value, "{") {
					fields[key] = json.RawMessage(value)
				} else {
					fields[key], _ = json.Marshal(value)
				}
			default:
				fields[key], _ = json.Marshal(values[0])
			}
		}
	}
	trace, err := normalizeVideoMultipartFiles(fields, form.File)
	if err != nil {
		return service.VideoRequest{}, nil, err
	}
	encoded, err := json.Marshal(fields)
	if err != nil {
		return service.VideoRequest{}, nil, errors.New("invalid multipart video JSON value")
	}
	req, err := parseVideoTaskRequest(encoded)
	if err != nil {
		return req, nil, err
	}
	req.InputTrace = trace
	return req, encoded, nil
}

// Explicit invalid durations must not silently select a different billable job.
func parseVideoDuration(seconds, duration json.RawMessage) (int, error) {
	selected := 0
	for _, raw := range []json.RawMessage{seconds, duration} {
		if len(raw) == 0 {
			continue
		}
		value := string(raw)
		var text string
		if json.Unmarshal(raw, &text) == nil {
			value = strings.TrimSpace(text)
		}
		n, err := strconv.Atoi(value)
		if err != nil || n <= 0 {
			return 0, errors.New("seconds and duration must be positive integers when supplied")
		}
		if selected == 0 {
			selected = n
		} else if selected != n {
			return 0, errors.New("seconds and duration disagree")
		}
	}
	return selected, nil
}

// applyVideoGeometry 归一化分辨率与画面比例。
//
// Explicit resolution sets the tier, but size still supplies missing orientation.
// Model-specific upstream encoding happens after geometry validation.
func applyVideoGeometry(req *service.VideoRequest, resolution string) {
	res, aspect := parseVideoSize(req.Size)
	if req.AspectRatio == "" {
		req.AspectRatio = aspect
	}
	if res := strings.TrimSpace(resolution); res != "" {
		req.Resolution = res
		req.ResolutionExplicit = true
		return
	}
	if req.Size == "" {
		return
	}
	req.Resolution = res
}

// parseVideoSize 把 "1280x720" 换算成计费档位与画面比例。
func parseVideoSize(size string) (string, string) {
	parts := strings.SplitN(strings.ToLower(strings.TrimSpace(size)), "x", 2)
	if len(parts) != 2 {
		return "", ""
	}
	width, errW := strconv.Atoi(strings.TrimSpace(parts[0]))
	height, errH := strconv.Atoi(strings.TrimSpace(parts[1]))
	if errW != nil || errH != nil || width <= 0 || height <= 0 {
		return "", ""
	}
	long := width
	if height > width {
		long = height
	}
	if min(width, height) < 480 || long > 1920 {
		return "", ""
	}
	resolution := service.VideoBillingResolution480P
	switch {
	case long >= 1920:
		resolution = service.VideoBillingResolution1080P
	case long >= 1280:
		resolution = service.VideoBillingResolution720P
	}
	// 档位按长边定，比例按原始宽高定：720x1280 是 9:16，不能因为长边在前就算成 16:9。
	// Standard 480p widescreen rounds 853.33 pixels to an even 854. Keep
	// this allowance exact so genuinely conflicting geometry still fails.
	if width == 854 && height == 480 {
		return resolution, "16:9"
	}
	if width == 480 && height == 854 {
		return resolution, "9:16"
	}
	g := greatestCommonDivisor(width, height)
	return resolution, fmt.Sprintf("%d:%d", width/g, height/g)
}

func greatestCommonDivisor(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// multipartFileToDataURL 把上传的参考图转成 data URL。
//
// 上游的 input_reference 接受 HTTPS 直链或 data URL；网关没有中转图床，
// 所以本地文件只能内联。超过上限直接拒绝，避免把请求体撑爆。
func multipartFileToDataURL(file *multipart.FileHeader) (string, error) {
	if file == nil {
		return "", errors.New("input_reference file is missing")
	}
	if file.Size > videoMultipartMaxReferenceBytes {
		return "", fmt.Errorf("input_reference exceeds %d bytes", videoMultipartMaxReferenceBytes)
	}
	opened, err := file.Open()
	if err != nil {
		return "", errors.New("cannot read input_reference file")
	}
	defer func() { _ = opened.Close() }()
	data, err := io.ReadAll(io.LimitReader(opened, videoMultipartMaxReferenceBytes+1))
	if err != nil {
		return "", errors.New("cannot read input_reference file")
	}
	if len(data) == 0 {
		return "", errors.New("input_reference file is empty")
	}
	if len(data) > videoMultipartMaxReferenceBytes {
		return "", errors.New("input_reference file exceeds size limit")
	}
	contentType := strings.TrimSpace(strings.Split(http.DetectContentType(data), ";")[0])
	if !strings.HasPrefix(contentType, "image/") {
		return "", errors.New("input_reference must contain an image")
	}
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// finalizeVideoRequest 做字段清洗与提交前校验。
func finalizeVideoRequest(req service.VideoRequest) (service.VideoRequest, error) {
	req.Model = strings.TrimSpace(req.Model)
	req.Prompt = strings.TrimSpace(req.Prompt)
	req.ImageURL = strings.TrimSpace(req.ImageURL)
	req.Resolution = strings.TrimSpace(req.Resolution)
	if req.LastFrameURL != "" && req.ImageURL == "" {
		return req, errors.New("last_frame requires a first frame")
	}
	if req.ReasoningEffort != "" && req.ReasoningEffort != "low" && req.ReasoningEffort != "high" {
		return req, &service.VideoParameterError{Model: req.Model, Param: "reasoning_effort", Received: req.ReasoningEffort, Allowed: []string{"low", "high"}, Source: "gateway_input_schema", Message: "video reasoning_effort must be low or high"}
	}
	if req.AspectRatio != "" && req.AspectRatio != "adaptive" {
		parts := strings.Split(req.AspectRatio, ":")
		if len(parts) != 2 {
			return req, errors.New("aspect_ratio must be a positive width:height ratio")
		}
		w, ew := strconv.Atoi(parts[0])
		h, eh := strconv.Atoi(parts[1])
		if ew != nil || eh != nil || w <= 0 || h <= 0 || w > 10000 || h > 10000 {
			return req, errors.New("invalid aspect_ratio")
		}
	}
	if req.Size != "" {
		r, aspect := parseVideoSize(req.Size)
		if r == "" {
			return req, &service.VideoParameterError{Model: req.Model, Param: "size", Received: req.Size, Allowed: map[string]any{"min_short_edge": 480, "max_long_edge": 1920, "resolution_tiers": []string{"480p", "720p", "1080p"}}, Source: "gateway_input_schema", Message: "unsupported video size; use widthxheight with a short edge of at least 480 pixels and a long edge of at most 1920 pixels; selected model restrictions also apply"}
		}
		if (req.ResolutionExplicit && req.Resolution != r) || (req.AspectRatio != "" && req.AspectRatio != aspect) {
			return req, &service.VideoParameterError{Model: req.Model, Param: "size", Received: map[string]string{"size": req.Size, "resolution": req.Resolution, "aspect_ratio": req.AspectRatio}, Allowed: map[string]string{"size_resolution": r, "size_aspect_ratio": aspect}, Source: "gateway_input_schema", Message: fmt.Sprintf("size is invalid or conflicts with resolution: received size=%q resolution=%q aspect_ratio=%q; size implies resolution=%q aspect_ratio=%q; supply consistent values", req.Size, req.Resolution, req.AspectRatio, r, aspect)}
		}
	}
	if len(req.ReferenceURLs) > 100 || len(req.ReferenceVideos) > 30 || len(req.ReferenceAudio) > 30 {
		return req, errors.New("too many reference media items")
	}
	if req.Model == "" {
		return req, errors.New("model is required")
	}
	if req.Prompt == "" && req.ImageURL == "" {
		return req, errors.New("prompt or image is required")
	}
	if req.Resolution == "" {
		// 未指定时按最低档估价，但不回传上游（ResolutionExplicit 保持 false）。
		req.Resolution = service.VideoBillingResolution480P
	}
	if _, ok := service.LookupVideoBillingResolution(req.Resolution); !ok {
		return req, &service.VideoParameterError{Model: req.Model, Param: "resolution", Received: req.Resolution, Allowed: []string{"480p", "720p", "1080p"}, Source: "gateway_input_schema", Message: "resolution must be one of 480p, 720p, 1080p; selected model may support only a subset"}
	}
	return req, nil
}

// videoTaskIDParam 取任务 id。
//
// 同一套 handler 同时挂在 /v1/videos/tasks/:task_id（自有接口）和
// OpenAI 兼容的 /v1/videos/:request_id 上，两个路由的参数名不同。
func videoTaskIDParam(c *gin.Context) string {
	if id := strings.TrimSpace(c.Param("task_id")); id != "" {
		return id
	}
	return strings.TrimSpace(c.Param("request_id"))
}

// videoTaskError 把 service 层错误映射成 HTTP 响应。
func videoTaskError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	code := "VIDEO_TASK_ERROR"
	message := "video task failed"

	var infraErr *infraerrors.ApplicationError
	if errors.As(err, &infraErr) {
		if s := infraErr.Code; s >= 400 && s <= 599 {
			status = int(s)
		}
		if r := infraErr.Reason; r != "" {
			code = r
		}
		if m := infraErr.Message; m != "" {
			message = m
		}
	}
	var rejection *service.VideoUpstreamFailure
	if errors.As(err, &rejection) {
		status = rejection.ClientStatus()
		message = rejection.Detail.Message
	}
	if status >= 500 && err != nil {
		requestLogger(c, "handler.video_task.error").Warn("video_task.failed", zap.Error(err))
	}

	c.Header("Cache-Control", "no-store")
	detail := gin.H{"type": code, "code": code, "message": message}
	if rejection != nil {
		detail["upstream_status"] = rejection.Detail.UpstreamStatus
		detail["upstream_code"] = rejection.Detail.UpstreamCode
		detail["source"] = "upstream"
	}
	var parameter *service.VideoParameterError
	if errors.As(err, &parameter) {
		detail["model"] = parameter.Model
		detail["param"] = parameter.Param
		detail["received"] = parameter.Received
		detail["allowed"] = parameter.Allowed
		detail["source"] = parameter.Source
		if len(parameter.OmitFields) > 0 {
			detail["omit_fields"] = parameter.OmitFields
		}
	}
	c.JSON(status, gin.H{"error": detail})
}

// List 返回当前 Key 最近的视频任务。
func (h *VideoTaskHandler) List(c *gin.Context) {
	if !h.available() {
		videoTaskError(c, service.ErrVideoStorageUnavailable)
		return
	}
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		h.openAI.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	limit := 20
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	views, err := h.tasks.List(c.Request.Context(),
		service.VideoTaskOwner{UserID: apiKey.UserID, APIKeyID: apiKey.ID}, limit)
	if err != nil {
		videoTaskError(c, err)
		return
	}
	if views == nil {
		views = []*service.VideoTaskView{}
	}
	c.Header("Cache-Control", "no-store")
	for _, view := range views {
		videoPublicView(c, view)
	}
	c.JSON(http.StatusOK, gin.H{"object": "list", "data": views})
}

// Cancel 取消非终态任务。
//
// 一期只取消本地状态：上游是否停止生成取决于厂商能力，费用可能仍产生。
// 取消后任务不再结算（也不会扣费），上游若已完成则按 expires_at 清扫兜底。
func (h *VideoTaskHandler) Cancel(c *gin.Context) {
	if !h.available() {
		videoTaskError(c, service.ErrVideoStorageUnavailable)
		return
	}
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		h.openAI.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	view, err := h.tasks.Cancel(c.Request.Context(),
		service.VideoTaskOwner{UserID: apiKey.UserID, APIKeyID: apiKey.ID},
		videoTaskIDParam(c))
	if err != nil {
		videoTaskError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, videoPublicView(c, view))
}

// RetryStorage 对转存失败的任务重新下载转存，不重新生成。
func (h *VideoTaskHandler) RetryStorage(c *gin.Context) {
	if !h.available() {
		videoTaskError(c, service.ErrVideoStorageUnavailable)
		return
	}
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil || apiKey.UserID <= 0 || apiKey.ID <= 0 {
		h.openAI.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	owner := service.VideoTaskOwner{UserID: apiKey.UserID, APIKeyID: apiKey.ID}

	outcome, err := h.tasks.RetryStorage(c.Request.Context(), owner, videoTaskIDParam(c))
	if err != nil {
		videoTaskError(c, err)
		return
	}
	if outcome.Settlement != nil {
		if settleErr := h.settleAndComplete(c, apiKey, outcome.Settlement); settleErr != nil {
			h.openAI.errorResponse(c, http.StatusBadGateway, "api_error", "failed to record video usage")
			return
		}
		outcome.View = h.tasks.View(outcome.Settlement.Task)
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, videoPublicView(c, outcome.View))
}
