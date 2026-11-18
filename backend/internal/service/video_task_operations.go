package service

import (
	"context"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"go.uber.org/zap"
)

const (
	VideoWorkPoll       = "poll"
	VideoWorkStorage    = "storage"
	VideoWorkSettlement = "settlement"
	VideoWorkReview     = "review"
)

type VideoTaskFilter struct {
	Phase     string
	Status    string
	AccountID int64
	Search    string
	Limit     int
	Offset    int
}

type VideoTaskAction struct {
	ID             int64     `json:"id"`
	TaskID         string    `json:"task_id"`
	ActorID        int64     `json:"actor_id"`
	Action         string    `json:"action"`
	Reason         string    `json:"reason"`
	ProviderTaskID string    `json:"provider_task_id,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

type VideoTaskOperationsRepository interface {
	ListWork(context.Context, string, int) ([]*VideoTask, error)
	FinishWorkAttempt(context.Context, *VideoTask, error) error
	ListAdmin(context.Context, VideoTaskFilter) ([]*VideoTask, int, error)
	ListActions(context.Context, string) ([]VideoTaskAction, error)
	ApplyAction(context.Context, VideoTaskAction) error
}

type VideoTaskAdminView struct {
	*VideoTaskView
	AccountID            int64     `json:"account_id"`
	UserID               int64     `json:"user_id"`
	APIKeyID             int64     `json:"api_key_id"`
	Protocol             string    `json:"protocol"`
	ProviderTaskID       string    `json:"provider_task_id"`
	WorkPhase            string    `json:"work_phase"`
	RetryCount           int       `json:"retry_count"`
	NextAttemptAt        time.Time `json:"next_attempt_at"`
	Diagnostic           string    `json:"diagnostic"`
	HoldAmount           *float64  `json:"hold_amount"`
	ActualCost           *float64  `json:"actual_cost"`
	HasPendingSettlement bool      `json:"has_pending_settlement"`
	PreviewStatus        string    `json:"preview_status"`
}

func (s *VideoTaskService) AdminList(ctx context.Context, filter VideoTaskFilter) ([]VideoTaskAdminView, int, error) {
	repo, ok := s.repo.(VideoTaskOperationsRepository)
	if !ok {
		return nil, 0, ErrVideoTaskUnavailable
	}
	filter.Limit = max(1, min(100, filter.Limit))
	filter.Offset = max(0, filter.Offset)
	rows, total, err := repo.ListAdmin(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	views := make([]VideoTaskAdminView, 0, len(rows))
	for _, task := range rows {
		// Admin listings do not sign URLs or expose prompts, raw upstream payloads or credentials.
		view := videoTaskToView(task)
		view.Video = nil
		views = append(views, VideoTaskAdminView{VideoTaskView: view, AccountID: task.AccountID, UserID: task.UserID,
			APIKeyID: task.APIKeyID, Protocol: task.Protocol, ProviderTaskID: task.ProviderTaskID, WorkPhase: task.WorkPhase,
			RetryCount: task.RetryCount, NextAttemptAt: task.NextAttemptAt, Diagnostic: task.WorkError, HoldAmount: task.HoldAmount, ActualCost: task.ActualCost, HasPendingSettlement: task.PendingSettlement != nil, PreviewStatus: s.previewStatus(task)})
	}
	return views, total, nil
}

type VideoTaskPreview struct {
	Specifications *VideoSpecifications `json:"specifications,omitempty"`
	Status         string               `json:"status"`
	URL            string               `json:"url,omitempty"`
	ExpiresAt      int64                `json:"expires_at,omitempty"`
}

func (s *VideoTaskService) previewStatus(task *VideoTask) string {
	if task == nil {
		return "unavailable"
	}
	if task.StorageDeletedAt != nil || !task.ExpiresAt.After(time.Now()) || task.Status == VideoTaskExpired {
		return "expired"
	}
	if task.Status == VideoTaskQueued || task.Status == VideoTaskProcessing || task.PendingSettlement != nil {
		return "pending"
	}
	if videoContentReady(task) && s.contentDeliveryEnabled() {
		return "available"
	}
	return "unavailable"
}

// AdminPreview is called only by the administrator route. It never polls or
// resubmits upstream work and only signs locally stored, completed results.
func (s *VideoTaskService) AdminPreview(ctx context.Context, id string) (*VideoTaskPreview, error) {
	if s == nil || s.repo == nil {
		return nil, ErrVideoTaskUnavailable
	}
	if !videoContentTaskID.MatchString(id) {
		return nil, ErrVideoTaskNotFound
	}
	task, err := s.repo.GetByTaskID(ctx, id)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, ErrVideoTaskNotFound
	}
	preview := &VideoTaskPreview{Status: s.previewStatus(task), Specifications: videoTaskSpecifications(task)}
	if preview.Status == "available" {
		preview.ExpiresAt = min(time.Now().Add(videoContentLinkTTL).Unix(), task.ExpiresAt.Unix())
		preview.URL, err = s.contentLink(task)
		if err != nil {
			return nil, err
		}
	}
	return preview, nil
}

func (s *VideoTaskService) AdminActions(ctx context.Context, id string) ([]VideoTaskAction, error) {
	repo, ok := s.repo.(VideoTaskOperationsRepository)
	if !ok {
		return nil, ErrVideoTaskUnavailable
	}
	return repo.ListActions(ctx, id)
}

func (s *VideoTaskService) AdminTranslation(ctx context.Context, id string) (*VideoTranslationTrace, error) {
	task, err := s.repo.GetByTaskID(ctx, id)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, ErrVideoTaskNotFound
	}
	return task.TranslationTrace, nil
}

func (s *VideoTaskService) AdminAction(ctx context.Context, action VideoTaskAction) error {
	repo, ok := s.repo.(VideoTaskOperationsRepository)
	if !ok {
		return ErrVideoTaskUnavailable
	}
	action.Reason = strings.TrimSpace(action.Reason)
	if action.ActorID <= 0 || len(action.Reason) < 5 || len(action.Reason) > 1000 {
		return invalidVideoRequest(ErrVideoActionReason)
	}
	switch action.Action {
	case "retry", "resolve_without_charge":
	case "attach_provider_task":
		if len(action.ProviderTaskID) == 0 || len(action.ProviderTaskID) > 256 {
			return invalidVideoRequest(ErrVideoActionProviderID)
		}
		for _, c := range action.ProviderTaskID {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("_:-.", c)) {
				return invalidVideoRequest(ErrVideoActionProviderID)
			}
		}
	default:
		return ErrVideoRetryNotApplicable
	}
	return repo.ApplyAction(ctx, action)
}

// Successful polling stays at 10s. Consecutive failures back off to 5 minutes.
func VideoRetryDelay(attempt int) time.Duration {
	return time.Duration(min(300, 10*(1<<min(5, max(0, attempt-1))))) * time.Second
}

func (s *VideoTaskService) finishWorkAttempt(ctx context.Context, task *VideoTask, cause error) {
	if repo, ok := s.repo.(VideoTaskOperationsRepository); ok {
		doneCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if err := repo.FinishWorkAttempt(doneCtx, task, cause); err != nil {
			logger.L().Warn("video_task.retry_schedule_failed", zap.String("task_id", task.TaskID), zap.Error(err))
		}
	}
}
