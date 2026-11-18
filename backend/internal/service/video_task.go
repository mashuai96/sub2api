package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	// defaultVideoTaskTTL 是任务可查询的保留时长。上游视频本身通常也有
	// 24 小时保留期，超过后既查不到上游也无需继续占用客户的任务列表。
	defaultVideoTaskTTL = 24 * time.Hour
	// defaultVideoMaxInflightPerUser 是每用户同时进行中的任务上限，
	// 防止单个用户提交大量任务占满账号池。
	defaultVideoMaxInflightPerUser = 5
)

var (
	ErrVideoActionReason        = errors.New("an audit reason of 5-1000 bytes is required")
	ErrVideoActionProviderID    = errors.New("a valid upstream task id is required")
	ErrVideoTaskNotFound        = infraerrors.New(http.StatusNotFound, "VIDEO_TASK_NOT_FOUND", "video task not found")
	ErrVideoTaskForbidden       = infraerrors.New(http.StatusForbidden, "VIDEO_TASK_FORBIDDEN", "video task does not belong to this API key")
	ErrVideoTaskUnavailable     = infraerrors.New(http.StatusServiceUnavailable, "VIDEO_TASK_UNAVAILABLE", "video task storage is unavailable")
	ErrVideoStorageUnavailable  = infraerrors.New(http.StatusServiceUnavailable, "VIDEO_STORAGE_UNAVAILABLE", "object storage is not configured; async video requires object storage")
	ErrVideoTaskAccountGone     = infraerrors.New(http.StatusConflict, "VIDEO_TASK_ACCOUNT_UNAVAILABLE", "the account bound to this task is no longer available")
	ErrVideoTaskTooManyInflight = infraerrors.New(http.StatusTooManyRequests, "VIDEO_TASK_TOO_MANY_INFLIGHT", "too many in-flight video tasks for this user")
	ErrVideoStorageFailed       = infraerrors.New(http.StatusBadGateway, "VIDEO_STORAGE_FAILED", "failed to store the generated video")
	ErrVideoTaskNotCancelable   = infraerrors.New(http.StatusConflict, "VIDEO_TASK_NOT_CANCELABLE", "confirmed upstream cancellation is not supported for this task")
	ErrVideoUpstreamFailed      = infraerrors.New(http.StatusBadGateway, "VIDEO_UPSTREAM_FAILED", "video upstream request failed")
	ErrVideoAccountBusy         = infraerrors.New(http.StatusTooManyRequests, "VIDEO_ACCOUNT_BUSY", "the selected account already has too many in-flight video tasks")
	ErrVideoRetryNotApplicable  = infraerrors.New(http.StatusConflict, "VIDEO_RETRY_NOT_APPLICABLE", "storage retry is not available for this task")
	ErrVideoIdempotencyConflict = infraerrors.New(http.StatusConflict, "VIDEO_IDEMPOTENCY_CONFLICT", "Idempotency-Key was already used for another video request")
	ErrVideoInsufficientQuota   = infraerrors.New(http.StatusPaymentRequired, "VIDEO_INSUFFICIENT_QUOTA", "remaining quota cannot cover this video and existing reservations")
	ErrVideoInsufficientBalance = infraerrors.New(http.StatusPaymentRequired, "VIDEO_INSUFFICIENT_BALANCE", "remaining balance cannot cover this video and existing reservations")
)

// VideoTask 是 video_tasks 表的内存表示。
//
// 注意：本结构只承载任务状态与过程量，**不是账务源**。
// 真正的账务写入 usage_logs，与现有文本/图片计费共用同一条链路。
type VideoTask struct {
	ID        int64
	TaskID    string
	UserID    int64
	APIKeyID  int64
	GroupID   *int64
	AccountID int64

	Protocol      string
	Model         string
	UpstreamModel string

	ProviderTaskID string
	Status         VideoTaskStatus
	Progress       int

	RequestPayload             json.RawMessage
	AdapterSnapshot            *VideoAdapterSnapshot
	TranslationTrace           *VideoTranslationTrace
	BillingSnapshot            *VideoBillingSnapshot
	PendingSettlement          *VideoPendingSettlement
	ClaimToken                 string // runtime lease identity, never exposed publicly
	WorkPhase                  string
	RetryCount                 int
	NextAttemptAt              time.Time
	WorkError                  string
	ExpectedAccountFingerprint string

	// 计费快照。分辨率只能来自请求（xAI 状态不返回），
	// 必须随任务持久化，否则完成时只能按 480p 兜底导致少收。
	PricingMode          VideoPricingMode
	EstimatedResolution  string
	EstimatedDurationSec int
	BillingClaimedAt     *time.Time

	Result          json.RawMessage
	Error           json.RawMessage
	HTTPStatus      int
	DurationSeconds *int
	Resolution      *string
	Moderated       bool
	StorageKey      *string
	StoredAt        *time.Time
	// UpstreamVideoURL 只在转存失败后保留，供"只重试转存"使用。
	// 绝不进入对外视图：VideoTaskView 不含它，且 result JSONB 里也不会写它。
	UpstreamVideoURL *string
	// StorageDeletedAt 表示对象存储里的产物已由清理任务删除。
	// 账务行（usage_logs）不受影响，只是不再提供下载。
	StorageDeletedAt *time.Time

	HoldAmount *float64
	ActualCost *float64
	Currency   string
	HoldID     *string

	IdempotencyKey *string
	Attempts       int

	CreatedAt   time.Time
	SubmittedAt *time.Time
	CompletedAt *time.Time
	ExpiresAt   time.Time
}

// IsTerminal 报告任务是否已终结。
func (t *VideoTask) IsTerminal() bool {
	return t != nil && t.Status.IsTerminal()
}

// VideoTaskView 是返回给客户端的结构。刻意不含 user_id / api_key_id /
// account_id / hold 金额等内部字段。
type VideoTaskView struct {
	Specifications *VideoSpecifications `json:"specifications,omitempty"`
	Stage          string               `json:"stage,omitempty"`
	Retryable      bool                 `json:"retryable,omitempty"`
	RequiresReview bool                 `json:"requires_review,omitempty"`
	ID             string               `json:"id"`
	Object         string               `json:"object"`
	Status         string               `json:"status"`
	Progress       int                  `json:"progress"`
	Model          string               `json:"model"`
	Video          *VideoResult         `json:"video,omitempty"`
	Error          json.RawMessage      `json:"error,omitempty"`
	CreatedAt      int64                `json:"created_at"`
	CompletedAt    *int64               `json:"completed_at,omitempty"`
	ExpiresAt      int64                `json:"expires_at"`
	PollURL        string               `json:"poll_url,omitempty"`
	Moderated      bool                 `json:"moderated,omitempty"`
}

// VideoTaskCreateInput 是创建任务的入参。
type VideoTaskCreateInput struct {
	UserID         int64
	APIKeyID       int64
	GroupID        *int64
	AccountID      int64
	Protocol       string
	Model          string
	Request        VideoRequest
	PricingMode    VideoPricingMode
	Resolution     string
	DurationSec    int
	HoldAmount     float64
	HoldID         string
	IdempotencyKey string
	TTL            time.Duration
}

// VideoTaskRepository 是 video_tasks 的持久化端口。
type VideoTaskRepository interface {
	Create(ctx context.Context, task *VideoTask) (*VideoTask, error)
	GetByTaskID(ctx context.Context, taskID string) (*VideoTask, error)
	FindByIdempotencyKey(ctx context.Context, apiKeyID int64, key string) (*VideoTask, error)

	// MarkSubmitted 写入上游任务 ID。只有当前仍无 provider_task_id 时才更新，
	// 避免并发重复提交覆盖。
	MarkSubmitted(ctx context.Context, taskID, providerTaskID, upstreamModel string, raw json.RawMessage) error

	// ClaimBilling 原子领取结算权。返回 true 表示本次调用抢到，
	// 只有抢到的调用方才能写 usage_logs，防止客户端并发轮询重复扣费。
	ClaimBilling(ctx context.Context, taskID string) (bool, error)

	// ReleaseBillingClaim 在记账失败时释放结算权，让后续轮询可以重试。
	ReleaseBillingClaim(ctx context.Context, taskID string) error

	Complete(ctx context.Context, taskID string, update VideoTaskCompletion) error
	Fail(ctx context.Context, taskID, code, message string, httpStatus int) error
	MarkExpired(ctx context.Context, taskID string) error

	// CountInflight 统计用户在途任务数（queued + processing）。
	CountInflight(ctx context.Context, userID int64) (int, error)

	// CountInflightByAccount 统计账号在途任务数，用于账号级视频并发配额
	// （extra.video_concurrency），防止一个账号被长任务打爆。
	CountInflightByAccount(ctx context.Context, accountID int64) (int, error)

	// MarkCanceled 取消非终态任务。affected=false 说明已终结。
	MarkCanceled(ctx context.Context, taskID string) error

	// ListByUser 按创建时间倒序返回用户的任务。
	ListByUser(ctx context.Context, owner VideoTaskOwner, limit int) ([]*VideoTask, error)

	// MarkStorageFailed 把任务标记为失败并保留上游地址，供"只重试转存"。
	MarkStorageFailed(ctx context.Context, taskID, upstreamURL, message string) error

	// SetUpstreamVideoURL 记录/清除任务保留的上游地址。
	SetUpstreamVideoURL(ctx context.Context, taskID, upstreamURL string) error

	// ListStorableExpired 返回产物已转存且超过保留期、尚未删除对象的任务，
	// 供存储生命周期清理使用。
	ListStorableExpired(ctx context.Context, olderThan time.Time, limit int) ([]*VideoTask, error)

	// MarkStorageDeleted 标记对象已删除。
	MarkStorageDeleted(ctx context.Context, taskID string) error

	// ListExpired 返回已过期但未终结的任务，供清扫任务处理。
	ListExpired(ctx context.Context, limit int) ([]*VideoTask, error)
}

// VideoTaskFailureRecorder preserves safe upstream diagnostics in the existing JSON column.
type VideoTaskFailureRecorder interface {
	FailWithError(ctx context.Context, taskID string, failure VideoError, httpStatus int) error
}

// VideoTaskCompletion 是任务成功完成时要落库的字段。
type VideoTaskCompletion struct {
	PricingMode     VideoPricingMode
	Result          json.RawMessage
	DurationSeconds int
	Resolution      string
	Moderated       bool
	StorageKey      string
	ActualCost      float64
	HTTPStatus      int
}

// VideoTaskOwner 用于归属校验。
type VideoTaskOwner struct {
	UserID   int64
	APIKeyID int64
}

// videoTaskToView 把内部结构转成对外视图。
// OpenAI Videos 对外状态枚举。
//
// 内部枚举（VideoTaskStatus）刻意不绑定任何厂商命名，但对外必须吐协议值：
// 按文档写的客户端与官方 SDK 只认 in_progress / completed，看到 processing
// 或 succeeded 会一直轮询下去，永远判不出终态。
const (
	OpenAIVideoStatusQueued     = "queued"
	OpenAIVideoStatusInProgress = "in_progress"
	OpenAIVideoStatusCompleted  = "completed"
	OpenAIVideoStatusFailed     = "failed"
	OpenAIVideoStatusCanceled   = "canceled"
)

// openAIVideoStatus 把内部状态映射成 OpenAI Videos 协议值。
func openAIVideoStatus(status VideoTaskStatus) string {
	switch status {
	case VideoTaskQueued:
		return OpenAIVideoStatusQueued
	case VideoTaskProcessing:
		return OpenAIVideoStatusInProgress
	case VideoTaskSucceeded:
		return OpenAIVideoStatusCompleted
	case VideoTaskCanceled:
		return OpenAIVideoStatusCanceled
	case VideoTaskFailed, VideoTaskExpired:
		return OpenAIVideoStatusFailed
	default:
		return string(status)
	}
}

func videoTaskToView(task *VideoTask) *VideoTaskView {
	if task == nil {
		return nil
	}
	view := &VideoTaskView{
		ID:             task.TaskID,
		Object:         "video",
		Status:         openAIVideoStatus(task.Status),
		Progress:       task.Progress,
		Model:          task.Model,
		Error:          publicVideoTaskError(task),
		CreatedAt:      task.CreatedAt.Unix(),
		ExpiresAt:      task.ExpiresAt.Unix(),
		Moderated:      task.Moderated,
		Specifications: videoTaskSpecifications(task),
	}
	if task.CompletedAt != nil {
		completed := task.CompletedAt.Unix()
		view.CompletedAt = &completed
	}
	switch {
	case task.WorkPhase == VideoWorkReview && (!task.IsTerminal() || task.UpstreamVideoURL != nil || task.PendingSettlement != nil):
		view.Status, view.Stage, view.RequiresReview, view.CompletedAt = OpenAIVideoStatusInProgress, "review", true, nil
	case task.PendingSettlement != nil:
		view.Status, view.Stage, view.CompletedAt = OpenAIVideoStatusInProgress, "settlement", nil
	case task.Status == VideoTaskFailed && task.UpstreamVideoURL != nil && task.ExpiresAt.After(time.Now()):
		view.Status, view.Stage, view.Error, view.CompletedAt, view.Retryable = OpenAIVideoStatusInProgress, "storage_retry", nil, nil, true
	case task.Status == VideoTaskProcessing && task.ProviderTaskID == "":
		view.Stage, view.RequiresReview = "submission_unknown", true
	case task.Status == VideoTaskProcessing && task.WorkPhase == VideoWorkStorage:
		view.Stage = "storage"
	case task.Status == VideoTaskProcessing:
		view.Stage = "generating"
	case task.Status == VideoTaskSucceeded:
		view.Stage = "completed"
	}
	if task.StorageDeletedAt == nil && len(task.Result) > 0 && json.Valid(task.Result) {
		var result VideoResult
		if err := json.Unmarshal(task.Result, &result); err == nil {
			result.ResolutionSource = "billing_metadata_not_file_measurement"
			view.Video = &result
		}
	}
	if view.Status == OpenAIVideoStatusInProgress {
		view.PollURL = "/v1/videos/tasks/" + task.TaskID
	}
	return view
}

// Legacy diagnostics are untrusted. New provider failures carry sanitized metadata.
func publicVideoTaskError(task *VideoTask) json.RawMessage {
	if len(task.Error) == 0 && task.Status != VideoTaskFailed && task.Status != VideoTaskExpired {
		return nil
	}
	var stored VideoError
	_ = json.Unmarshal(task.Error, &stored)
	public := VideoError{Code: "VIDEO_GENERATION_FAILED", Message: "video generation failed; contact support with this task id"}
	switch stored.Code {
	case "VIDEO_SUBMIT_OUTCOME_UNKNOWN":
		public = VideoError{Code: stored.Code, Message: "submission outcome is unknown; do not resubmit; contact support with this task id"}
	case "VIDEO_STORAGE_FAILED":
		public = VideoError{Code: stored.Code, Message: "failed to store the generated video; retry storage for this task"}
	case "VIDEO_SUBMIT_FAILED":
		public = VideoError{Code: stored.Code, Message: "video upstream submission failed"}
	case "VIDEO_RESULT_EMPTY":
		public = VideoError{Code: stored.Code, Message: "upstream returned no video"}
	}
	if (stored.Code == "VIDEO_SUBMIT_FAILED" || stored.Code == "VIDEO_GENERATION_FAILED") && stored.UpstreamCode != "" {
		public = stored
		public.Message = sanitizeVideoErrorMessage(stored.Message, nil)
		public.UpstreamCode = sanitizeVideoErrorCode(stored.UpstreamCode, nil)
	}
	if task.Status == VideoTaskExpired {
		public = VideoError{Code: "VIDEO_TASK_EXPIRED", Message: "video task expired"}
	}
	if stored.Code == "VIDEO_GENERATION_FAILED" && stored.UpstreamStatus >= 200 && stored.UpstreamStatus < 300 && task.Status == VideoTaskFailed {
		public.Hint = "The status query succeeded, but the upstream task failed. Do not automatically resubmit; a new request may incur a new charge."
		if public.Message == "video generation failed" || public.Message == "" {
			public.Message = "Upstream reported video generation failure without a specific reason; contact support with this task ID"
		}
	}
	payload, _ := json.Marshal(public)
	return payload
}

// videoTaskStatusIsInflight 报告状态是否计入在途配额。
func videoTaskStatusIsInflight(status VideoTaskStatus) bool {
	return status == VideoTaskQueued || status == VideoTaskProcessing
}

// Keep unknown upstream tiers so settlement can reject them, never bill as 480p.
func normalizeVideoTaskResolution(resolution string) string {
	resolution = strings.TrimSpace(resolution)
	if resolution == "" {
		return ""
	}
	if normalized, ok := LookupVideoBillingResolution(resolution); ok {
		return normalized
	}
	return resolution
}
