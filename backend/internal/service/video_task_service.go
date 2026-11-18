package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type AccountResolver interface {
	GetByID(context.Context, int64) (*Account, error)
}

type VideoTaskService struct {
	repo        VideoTaskRepository
	pricing     VideoGroupPricingRepository
	accounts    AccountResolver
	billing     *BillingService
	uploader    *VideoResultUploader
	upstream    HTTPUpstream
	cfg         *config.Config
	ttl         time.Duration
	createMu    sync.Mutex // fallback repositories; SQL uses cross-process transaction locks
	adaptations *SettingService
}

func NewVideoTaskService(repo VideoTaskRepository, pricing VideoGroupPricingRepository, accounts AccountResolver, billing *BillingService, uploader *VideoResultUploader, upstream HTTPUpstream, cfg *config.Config) *VideoTaskService {
	EnsureDefaultVideoProviders(cfg)
	return &VideoTaskService{repo: repo, pricing: pricing, accounts: accounts, billing: billing, uploader: uploader, upstream: upstream, cfg: cfg, ttl: defaultVideoTaskTTL}
}
func (s *VideoTaskService) Enabled() bool {
	return s != nil && s.repo != nil && s.uploader != nil && s.uploader.Enabled()
}

// PresignByStorageKey 为转存对象生成带签名的临时下载地址。
// 供用量记录等展示场景使用：调用方（/usage、/admin/usage）已经过会话鉴权
// 且只能看到归属范围内的记录，因此这里不再做任务归属校验。
func (s *VideoTaskService) PresignByStorageKey(ctx context.Context, key string) (string, error) {
	if s == nil || s.uploader == nil {
		return "", ErrVideoStorageUnavailable
	}
	if s.contentDeliveryEnabled() {
		return s.contentLinkByKey(ctx, key)
	}
	return s.uploader.DownloadURL(ctx, key)
}

type CreateInput struct {
	UserID          int64
	APIKeyID        int64
	GroupID         *int64
	Account         *Account
	Protocol        string
	Request         VideoRequest
	IdempotencyKey  string
	BillingSnapshot *VideoBillingSnapshot
	Normalization   []VideoFieldChange
	RequestID       string
}

func (s *VideoTaskService) Create(ctx context.Context, in CreateInput) (*VideoTask, error) {
	if !s.Enabled() {
		return nil, ErrVideoStorageUnavailable
	}
	if in.Account == nil {
		return nil, errors.New("account is required")
	}
	originalAccount := in.Account
	submittedRequest := in.Request
	prepared, request, capability, err := s.prepareVideoRequest(ctx, in.Account, in.Request)
	if err != nil {
		return nil, invalidVideoRequest(err)
	}
	in.Account, in.Request = prepared, request
	provider, ok := videoProviderForAccount(in.Account, in.Protocol)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrVideoProviderNotFound, in.Protocol)
	}
	// Preserve the submitted shape for idempotency. Pricing and submission use
	// the documented account default when the client omitted geometry.
	profile, err := matchingVideoProfile(in.Account, in.Request.Model)
	if err != nil {
		return nil, invalidVideoRequest(err)
	}
	if (in.Protocol == VideoProtocolGrok || in.Protocol == VideoProtocolSeedanceArk) && in.Request.Quality != "" {
		return nil, invalidVideoRequest(errors.New("this video protocol does not accept quality; use resolution or a JSON adapter"))
	}
	if in.Protocol != VideoProtocolJSON && len(in.Request.Extra) > 0 {
		return nil, invalidVideoRequest(errors.New("extra video fields require a configured JSON adapter"))
	}
	pricing, err := s.loadPricing(ctx, in.GroupID, in.Request.Model)
	if err != nil {
		return nil, err
	}
	pricedRequest := in.Request
	pricedRequest.DurationSec = capability.NormalizeDuration(in.Request.DurationSec)
	if err := requireExplicitVideoPrice(pricing, pricedRequest); err != nil {
		return nil, err
	}
	strict := *pricing
	strict.Strict = true
	pricing = &strict
	if s.billing != nil {
		pricing, err = s.billing.freezeVideoPricing(in.Request.Model, pricing)
		if err != nil {
			return nil, err
		}
	}
	mode := VideoPricingPerSecond
	if pricing != nil {
		mode = pricing.Mode
	}
	resolution := NormalizeVideoBillingResolutionOrDefault(in.Request.Resolution)
	duration := capability.NormalizeDuration(in.Request.DurationSec)
	payload, err := json.Marshal(submittedRequest)
	if err != nil {
		return nil, err
	}
	snapshot := in.BillingSnapshot
	if snapshot == nil {
		snapshot = &VideoBillingSnapshot{RateMultiplier: 1, AccountRateMultiplier: in.Account.BillingRateMultiplier()}
	}
	// Do not mutate metadata owned by the request or retain live Group pointers.
	snapshotBytes, err := json.Marshal(snapshot)
	if err != nil {
		return nil, err
	}
	snapshot = nil
	if err := json.Unmarshal(snapshotBytes, &snapshot); err != nil {
		return nil, err
	}
	snapshot.AccountType = in.Account.Type
	if s.cfg != nil && s.cfg.RunMode == config.RunModeSimple {
		snapshot.SimpleMode, snapshot.ReserveBalance = true, false
		snapshot.SubscriptionID = nil
		snapshot.SimpleModeKeyRateLimit = s.cfg.SimpleModeKeyRateLimitEnabled && (snapshot.RateLimit5h > 0 || snapshot.RateLimit1d > 0 || snapshot.RateLimit7d > 0)
	}
	snapshot.Pricing = pricing
	snapshot.RateMultiplier = effectiveVideoRateMultiplier(pricing, snapshot.RateMultiplier)
	if !validVideoMoney(snapshot.RateMultiplier) || !validVideoMoney(snapshot.AccountRateMultiplier) {
		return nil, errors.New("invalid video billing multiplier")
	}
	task := &VideoTask{TaskID: "vidtask_" + strings.ReplaceAll(uuid.NewString(), "-", ""), UserID: in.UserID, APIKeyID: in.APIKeyID, GroupID: in.GroupID,
		AccountID: in.Account.ID, Protocol: in.Protocol, Model: in.Request.Model, Status: VideoTaskQueued, RequestPayload: payload, PricingMode: mode,
		EstimatedResolution: resolution, EstimatedDurationSec: duration, Currency: "USD", ExpiresAt: time.Now().UTC().Add(s.ttl), BillingSnapshot: snapshot}
	task.AdapterSnapshot, err = videoSnapshotForAccount(in.Account)
	if err != nil {
		return nil, err
	}
	task.TranslationTrace = &VideoTranslationTrace{RequestID: in.RequestID, SourceID: task.AdapterSnapshot.SourceID, Version: task.AdapterSnapshot.Version, Revision: task.AdapterSnapshot.Revision, Steps: append([]VideoFieldChange{}, in.Normalization...)}
	request = in.Request
	request.Model = in.Account.GetMappedModel(in.Request.Model)
	if profile.UpstreamModel != "" {
		request.Model = profile.UpstreamModel
	}
	request.Resolution, request.DurationSec = resolution, duration
	task.TranslationTrace.Steps = append(task.TranslationTrace.Steps, VideoFieldChange{Stage: "routing", From: "model", To: "model", Action: "model_mapping", Before: safeVideoTraceValue("model", in.Request.Model), After: safeVideoTraceValue("model", request.Model)})
	if cfg := task.AdapterSnapshot.Transport; cfg != nil && (cfg.Rules != nil || cfg.BasePayload != "") {
		_, steps, err := buildConfiguredVideoPayload(cfg, in.Account, request)
		if err != nil {
			return nil, invalidVideoRequest(err)
		}
		task.TranslationTrace.Steps = append(task.TranslationTrace.Steps, steps...)
	} else {
		task.TranslationTrace.Steps = append(task.TranslationTrace.Steps, videoBooleanPolicyTrace(in.Request, profile)...)
	}
	task.ExpectedAccountFingerprint, err = VideoAccountFingerprint(originalAccount)
	if err != nil {
		return nil, err
	}
	if key := strings.TrimSpace(in.IdempotencyKey); key != "" {
		task.IdempotencyKey = &key
	}
	if s.billing != nil {
		hold := s.billing.EstimateVideoTaskHold(mode, in.Request, capability, pricing, snapshot.RateMultiplier)
		if snapshot.SimpleMode && !snapshot.SimpleModeKeyRateLimit {
			hold = 0
		}
		task.HoldAmount = &hold
	}
	var created *VideoTask
	if durable, ok := s.repo.(DurableVideoTaskRepository); ok {
		limit := defaultVideoMaxInflightPerUser
		if pricing != nil {
			limit = pricing.MaxInflightPerUser
		}
		created, err = durable.CreateGuarded(ctx, task, limit, in.Account.getExtraInt("video_concurrency"))
	} else {
		s.createMu.Lock()
		err = s.checkInflightQuota(ctx, in.UserID, pricing)
		if err == nil {
			err = s.checkAccountConcurrency(ctx, in.Account)
		}
		if err == nil {
			created, err = s.repo.Create(ctx, task)
		}
		s.createMu.Unlock()
	}
	if err != nil {
		return nil, err
	}
	if created.TaskID != task.TaskID {
		return created, nil
	} // serialized idempotency replay

	// A disconnected submitter must not orphan a task already accepted upstream.
	submitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	providerID, raw, submitErr := provider.Submit(submitCtx, newVideoRuntime(in.Account, s.upstream), request)
	if submitErr != nil {
		if errors.Is(submitErr, ErrVideoSubmitOutcomeUnknown) {
			if durable, ok := s.repo.(DurableVideoTaskRepository); ok {
				persistCtx, done := context.WithTimeout(context.Background(), 10*time.Second)
				defer done()
				if err := durable.MarkSubmissionUncertain(persistCtx, created.TaskID); err != nil {
					return created, err
				}
				created.Status = VideoTaskProcessing
				created.Error = json.RawMessage(`{"code":"VIDEO_SUBMIT_OUTCOME_UNKNOWN","message":"Upstream submission may have been accepted; contact support with this task id."}`)
				logger.L().Warn("video_task.submit_outcome_unknown", zap.String("task_id", created.TaskID), zap.Error(submitErr))
				return created, nil
			}
		}
		failure := VideoError{Code: "VIDEO_SUBMIT_FAILED", Message: sanitizeVideoErrorMessage(submitErr.Error(), newVideoRuntime(in.Account, nil))}
		status := http.StatusBadGateway
		var rejection *VideoUpstreamFailure
		if errors.As(submitErr, &rejection) {
			failure = rejection.Detail
			failure.Code = "VIDEO_SUBMIT_FAILED"
			status = rejection.ClientStatus()
		}
		var persistErr error
		if recorder, ok := s.repo.(VideoTaskFailureRecorder); ok {
			persistErr = recorder.FailWithError(submitCtx, created.TaskID, failure, status)
		} else {
			persistErr = s.repo.Fail(submitCtx, created.TaskID, failure.Code, failure.Message, status)
		}
		if persistErr != nil {
			return created, persistErr
		}
		created.Status = VideoTaskFailed
		created.HTTPStatus = status
		created.Error, _ = json.Marshal(failure)
		return created, ErrVideoUpstreamFailed.WithCause(submitErr)
	}
	upstreamModel := firstNonEmptyValue(gjsonString(raw, "model"), request.Model)
	// Persist the accepted upstream ID with a fresh, bounded context even if the
	// upstream request consumed its entire deadline. Never report success on loss.
	persistCtx, persistCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer persistCancel()
	for attempt := 0; attempt < 3; attempt++ {
		err = s.repo.MarkSubmitted(persistCtx, created.TaskID, providerID, upstreamModel, raw)
		if err == nil {
			break
		}
	}
	if err != nil {
		logger.L().Error("video_task.accepted_persistence_failed", zap.String("task_id", created.TaskID), zap.String("provider_task_id", providerID), zap.Error(err))
		return created, ErrVideoTaskUnavailable.WithCause(err)
	}
	created.ProviderTaskID, created.UpstreamModel, created.Status = providerID, upstreamModel, VideoTaskProcessing
	return created, nil
}

func invalidVideoRequest(err error) error {
	return infraerrors.New(http.StatusBadRequest, "INVALID_VIDEO_REQUEST", err.Error()).WithCause(err)
}

type QueryOutcome struct {
	View       *VideoTaskView
	Settlement *VideoSettlement
}
type VideoSettlement struct {
	Task       *VideoTask
	Account    *Account
	Cost       *CostBreakdown
	Completion VideoTaskCompletion
}

func (s *VideoTaskService) acquire(ctx context.Context, task *VideoTask) (bool, error) {
	if repo, ok := s.repo.(DurableVideoTaskRepository); ok {
		task.ClaimToken = uuid.NewString()
		return repo.ClaimProcessing(ctx, task.TaskID, task.ClaimToken)
	}
	return s.repo.ClaimBilling(ctx, task.TaskID)
}
func (s *VideoTaskService) ReleaseSettlementClaim(ctx context.Context, task *VideoTask) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if repo, ok := s.repo.(DurableVideoTaskRepository); ok && task.ClaimToken != "" {
		return repo.ReleaseProcessing(ctx, task.TaskID, task.ClaimToken)
	}
	return s.repo.ReleaseBillingClaim(ctx, task.TaskID)
}
func (s *VideoTaskService) ReleaseBillingClaim(ctx context.Context, taskID string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return s.repo.ReleaseBillingClaim(ctx, taskID)
}

func (s *VideoTaskService) Get(ctx context.Context, owner VideoTaskOwner, taskID string) (*QueryOutcome, error) {
	if _, ok := s.repo.(VideoTaskOperationsRepository); ok {
		task, err := s.loadOwnedTask(ctx, owner, taskID)
		if err != nil {
			return nil, err
		}
		return &QueryOutcome{View: s.View(task)}, nil
	}
	return s.process(ctx, owner, taskID)
}

func (s *VideoTaskService) process(ctx context.Context, owner VideoTaskOwner, taskID string, expectedPhase ...string) (out *QueryOutcome, err error) {
	task, err := s.loadOwnedTask(ctx, owner, taskID)
	if err != nil {
		return nil, err
	}
	if len(expectedPhase) > 0 && task.WorkPhase != expectedPhase[0] {
		return &QueryOutcome{View: s.View(task)}, nil
	}
	if task.WorkPhase == VideoWorkStorage {
		return s.retryStorage(ctx, owner, taskID)
	}
	if task.IsTerminal() && task.PendingSettlement == nil {
		return &QueryOutcome{View: s.View(task)}, nil
	}
	if task.ProviderTaskID == "" && task.PendingSettlement == nil {
		// Submission is still in progress. The sweeper handles abandoned submissions.
		return &QueryOutcome{View: s.View(task)}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()
	claimed, err := s.acquire(ctx, task)
	if err != nil {
		return nil, err
	}
	if !claimed {
		return &QueryOutcome{View: s.View(task)}, nil
	}
	defer func() {
		if out == nil || out.Settlement == nil {
			s.finishWorkAttempt(ctx, task, err)
			_ = s.ReleaseSettlementClaim(ctx, task)
		}
	}()
	token := task.ClaimToken
	fresh, err := s.loadOwnedTask(ctx, owner, taskID)
	if err != nil {
		return nil, err
	}
	task = fresh
	task.ClaimToken = token
	if len(expectedPhase) > 0 && task.WorkPhase != expectedPhase[0] {
		return &QueryOutcome{View: s.View(task)}, nil
	}
	if task.Status == VideoTaskSucceeded || task.Status == VideoTaskExpired || task.Status == VideoTaskCanceled {
		return &QueryOutcome{View: s.View(task)}, nil
	}
	account, err := s.accounts.GetByID(ctx, task.AccountID)
	if err != nil || account == nil {
		if task.PendingSettlement == nil || task.BillingSnapshot == nil {
			return nil, ErrVideoTaskAccountGone
		}
		// Finished output and immutable billing metadata no longer need credentials.
		account = &Account{ID: task.AccountID, Type: task.BillingSnapshot.AccountType}
	}
	if task.PendingSettlement != nil {
		pending := task.PendingSettlement
		return &QueryOutcome{View: s.View(task), Settlement: &VideoSettlement{Task: task, Account: account, Cost: pending.Cost, Completion: pending.Completion}}, nil
	}
	if err := validateVideoTaskAccountBinding(account, task.AdapterSnapshot); err != nil {
		return nil, err
	}
	account = videoAccountWithSnapshot(account, task.AdapterSnapshot)
	provider, ok := videoProviderForAccount(account, task.Protocol)
	if !ok {
		return nil, ErrVideoProviderNotFound
	}
	progress, err := provider.Query(ctx, newVideoRuntime(account, s.upstream), task.ProviderTaskID)
	if err != nil {
		return nil, ErrVideoUpstreamFailed.WithCause(err)
	} // worker retries; never convert transient failures into success
	if repo, ok := s.repo.(DurableVideoTaskRepository); ok {
		if err := repo.SaveProgress(ctx, task, progress.Progress, progress.Raw); err != nil {
			return nil, err
		}
	}
	switch progress.Status {
	case VideoTaskSucceeded:
		return s.settle(ctx, task, account, progress)
	case VideoTaskFailed, VideoTaskCanceled:
		code, message := "VIDEO_GENERATION_FAILED", "video generation failed"
		upstreamStatus := 0
		if progress.Error != nil {
			code, message = progress.Error.Code, progress.Error.Message
			upstreamStatus = progress.Error.UpstreamStatus
		}
		failure := VideoError{Code: "VIDEO_GENERATION_FAILED", Message: sanitizeVideoErrorMessage(message, newVideoRuntime(account, nil)),
			UpstreamStatus: upstreamStatus, UpstreamCode: sanitizeVideoErrorCode(code, newVideoRuntime(account, nil))}
		if err := s.finishProcessing(ctx, task, VideoTaskFailed, &failure); err != nil {
			return nil, err
		}
		task.Status = VideoTaskFailed
		task.Error, _ = json.Marshal(failure)
	case VideoTaskExpired:
		if err := s.finishProcessing(ctx, task, VideoTaskExpired, nil); err != nil {
			return nil, err
		}
		task.Status = VideoTaskExpired
	default:
		task.Progress = max(0, min(99, progress.Progress))
	}
	return &QueryOutcome{View: s.View(task)}, nil
}

// The processing lease is acquired before downloading, so concurrent polls do
// not allocate duplicate video buffers or race object writes.
func (s *VideoTaskService) settle(ctx context.Context, task *VideoTask, account *Account, progress VideoProgress) (*QueryOutcome, error) {
	result := progress.Result
	if result == nil {
		result = &VideoResult{}
	}
	var submitted VideoRequest
	_ = json.Unmarshal(task.RequestPayload, &submitted)
	result.Quality = submitted.Quality
	result.DurationSec = firstNonZeroInt(result.DurationSec, task.EstimatedDurationSec, VideoBillingDefaultDurationSeconds)
	if result.DurationSec < 1 || result.DurationSec > 3600 {
		return nil, errors.New("upstream returned an invalid video duration")
	}
	result.Resolution = firstNonEmptyValue(result.Resolution, task.EstimatedResolution)
	var ok bool
	result.Resolution, ok = LookupVideoBillingResolution(result.Resolution)
	if !ok {
		return nil, infraerrors.New(http.StatusConflict, "VIDEO_RESULT_INVALID_RESOLUTION", "upstream returned an unsupported video resolution; operator review is required")
	}
	completion := VideoTaskCompletion{Moderated: result.Moderated, HTTPStatus: 200, DurationSeconds: result.DurationSec, Resolution: result.Resolution}
	pricing, rate, err := s.taskPricing(ctx, task)
	if err != nil {
		return nil, err
	}
	submitted.Resolution, submitted.DurationSec, submitted.Quality = result.Resolution, result.DurationSec, result.Quality
	if pricing != nil && pricing.Strict {
		if err := requireExplicitVideoPrice(pricing, submitted); err != nil {
			return nil, err
		}
	}
	cost := &CostBreakdown{}
	if s.billing != nil {
		cost, completion.PricingMode = s.billing.CalculateVideoRequestCost(task.PricingMode, submitted, pricing, rate)
	}
	cost.ActualCost = QuantizeUsageBillingAmount(cost.ActualCost)
	// A provider must not turn an admitted task into an unreserved debit.
	checkHold := task.BillingSnapshot == nil || !task.BillingSnapshot.SimpleMode || task.BillingSnapshot.SimpleModeKeyRateLimit
	if task.HoldAmount != nil && checkHold && cost.ActualCost > QuantizeUsageBillingAmount(*task.HoldAmount) {
		return nil, infraerrors.New(http.StatusConflict, "VIDEO_HOLD_EXCEEDED", "actual video cost exceeds the reserved amount; operator review is required")
	}
	completion.ActualCost = cost.ActualCost
	if task.BillingSnapshot != nil && task.BillingSnapshot.SimpleMode {
		completion.ActualCost = 0
	}
	if result.UpstreamURL != "" {
		// Save billable dimensions before a potentially failing download, so a storage
		// retry cannot replace the actual duration with the submitted estimate.
		if durable, ok := s.repo.(DurableVideoTaskRepository); ok {
			if err := durable.SaveOutputMetadata(ctx, task, result); err != nil {
				return nil, err
			}
		} else if err := s.repo.SetUpstreamVideoURL(ctx, task.TaskID, result.UpstreamURL); err != nil {
			return nil, err
		}
		if _, ok := s.repo.(VideoTaskOperationsRepository); ok && task.WorkPhase == VideoWorkPoll {
			return &QueryOutcome{View: s.View(task)}, nil
		}
		stored, err := s.uploader.UploadWithHeaders(ctx, task.TaskID, result.UpstreamURL, result.UpstreamHeaders)
		if err != nil {
			var failErr error
			if durable, ok := s.repo.(DurableVideoTaskRepository); ok {
				failErr = durable.MarkStorageFailedClaimed(ctx, task, result.UpstreamURL, err.Error())
			} else {
				failErr = s.repo.MarkStorageFailed(ctx, task.TaskID, result.UpstreamURL, err.Error())
			}
			if failErr != nil {
				return nil, failErr
			}
			task.Status = VideoTaskFailed
			task.UpstreamVideoURL = &result.UpstreamURL
			task.Error, _ = json.Marshal(VideoError{Code: "VIDEO_STORAGE_FAILED"})
			if _, ok := s.repo.(VideoTaskOperationsRepository); ok {
				return nil, ErrVideoStorageFailed.WithCause(err)
			}
			return &QueryOutcome{View: s.View(task)}, nil
		}
		result.URL, result.ContentType = stored.URL, stored.ContentType
		completion.StorageKey = stored.Key
	} else if !result.Moderated {
		if err := s.finishProcessing(ctx, task, VideoTaskFailed, &VideoError{Code: "VIDEO_RESULT_EMPTY", Message: "upstream returned no video"}); err != nil {
			return nil, err
		}
		task.Status = VideoTaskFailed
		return &QueryOutcome{View: s.View(task)}, nil
	}
	completion.Result, err = json.Marshal(result)
	if err != nil {
		return nil, err
	}
	settlement := &VideoSettlement{Task: task, Account: account, Cost: cost, Completion: completion}
	if repo, ok := s.repo.(DurableVideoTaskRepository); ok {
		if err := repo.SaveSettlement(ctx, task, settlement); err != nil {
			return nil, err
		}
		settlement.Cost, settlement.Completion = task.PendingSettlement.Cost, task.PendingSettlement.Completion
	}
	if _, ok := s.repo.(VideoTaskOperationsRepository); ok {
		return &QueryOutcome{View: s.View(task)}, nil
	}
	// A result is not public until accounting commits.
	return &QueryOutcome{View: s.View(task), Settlement: settlement}, nil
}
func (s *VideoTaskService) taskPricing(ctx context.Context, task *VideoTask) (*VideoGroupPricing, float64, error) {
	if task.BillingSnapshot != nil {
		return task.BillingSnapshot.Pricing, task.BillingSnapshot.RateMultiplier, nil
	}
	pricing, err := s.loadPricing(ctx, task.GroupID)
	return pricing, effectiveVideoRateMultiplier(pricing, 1), err
}
func (s *VideoTaskService) CompleteWithSettlement(ctx context.Context, settlement *VideoSettlement) error {
	if settlement == nil || settlement.Task == nil {
		return nil
	}
	if _, durable := s.repo.(DurableVideoTaskRepository); durable {
		// Production has already committed completion inside the billing transaction.
		stored, err := s.repo.GetByTaskID(ctx, settlement.Task.TaskID)
		if err != nil {
			return err
		}
		if stored.Status != VideoTaskSucceeded {
			return ErrVideoTaskUnavailable
		}
		*settlement.Task = *stored
		return nil
	}
	if err := s.repo.Complete(ctx, settlement.Task.TaskID, settlement.Completion); err != nil {
		return err
	}
	task, c := settlement.Task, settlement.Completion
	now := time.Now().UTC()
	task.Status, task.Progress, task.CompletedAt = VideoTaskSucceeded, 100, &now
	task.Error, task.Result = nil, c.Result
	task.Moderated, task.DurationSeconds, task.Resolution = c.Moderated, &c.DurationSeconds, &c.Resolution
	task.ActualCost, task.StorageKey, task.StoredAt = &c.ActualCost, &c.StorageKey, &now
	task.UpstreamVideoURL, task.PendingSettlement = nil, nil
	return nil
}
func (s *VideoTaskService) loadOwnedTask(ctx context.Context, owner VideoTaskOwner, id string) (*VideoTask, error) {
	task, err := s.repo.GetByTaskID(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if task.UserID != owner.UserID || task.APIKeyID != owner.APIKeyID {
		return nil, ErrVideoTaskNotFound
	}
	return task, nil
}
func (s *VideoTaskService) FindByIdempotencyKey(ctx context.Context, owner VideoTaskOwner, key string) (*VideoTask, error) {
	task, err := s.repo.FindByIdempotencyKey(ctx, owner.APIKeyID, key)
	if err != nil {
		return nil, err
	}
	if task.UserID != owner.UserID {
		return nil, ErrVideoTaskNotFound
	}
	return task, nil
}
func (s *VideoTaskService) loadPricing(ctx context.Context, groupID *int64, model ...string) (*VideoGroupPricing, error) {
	if s.pricing == nil || groupID == nil || *groupID <= 0 {
		return nil, nil
	}
	if repo, ok := s.pricing.(interface {
		GetVideoModelPricing(context.Context, int64, string) (*VideoGroupPricing, error)
	}); ok && len(model) > 0 {
		return repo.GetVideoModelPricing(ctx, *groupID, model[0])
	}
	return s.pricing.GetVideoGroupPricing(ctx, *groupID)
}
func (s *VideoTaskService) checkInflightQuota(ctx context.Context, userID int64, pricing *VideoGroupPricing) error {
	limit := defaultVideoMaxInflightPerUser
	if pricing != nil {
		limit = pricing.MaxInflightPerUser
	}
	if limit <= 0 {
		return nil
	}
	count, err := s.repo.CountInflight(ctx, userID)
	if err != nil {
		return err
	}
	if count >= limit {
		return ErrVideoTaskTooManyInflight
	}
	return nil
}
func (s *VideoTaskService) checkAccountConcurrency(ctx context.Context, account *Account) error {
	if account == nil || account.getExtraInt("video_concurrency") <= 0 {
		return nil
	}
	count, err := s.repo.CountInflightByAccount(ctx, account.ID)
	if err != nil {
		return err
	}
	if count >= account.getExtraInt("video_concurrency") {
		return ErrVideoAccountBusy
	}
	return nil
}
func (s *VideoTaskService) View(task *VideoTask) *VideoTaskView {
	view := videoTaskToView(task)
	if view != nil && view.Video != nil && s.contentDeliveryEnabled() {
		view.Video.URL, _ = s.contentLink(task)
		return view
	}
	if view != nil && view.Video != nil && task.StorageKey != nil && task.StorageDeletedAt == nil && s.uploader != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		url, err := s.uploader.DownloadURL(ctx, *task.StorageKey)
		if err != nil {
			view.Video.URL = ""
		} else if url != "" {
			view.Video.URL = url
		}
	}
	return view
}

func (s *VideoTaskService) finishProcessing(ctx context.Context, task *VideoTask, status VideoTaskStatus, failure *VideoError) error {
	if repo, ok := s.repo.(DurableVideoTaskRepository); ok {
		return repo.FinishProcessing(ctx, task, status, failure)
	}
	if status == VideoTaskExpired {
		return s.repo.MarkExpired(ctx, task.TaskID)
	}
	if recorder, ok := s.repo.(VideoTaskFailureRecorder); ok {
		return recorder.FailWithError(ctx, task.TaskID, *failure, http.StatusBadGateway)
	}
	return s.repo.Fail(ctx, task.TaskID, failure.Code, failure.Message, 502)
}

func (s *VideoTaskService) DownloadURL(ctx context.Context, owner VideoTaskOwner, id string) (string, error) {
	task, err := s.loadOwnedTask(ctx, owner, id)
	if err != nil {
		return "", err
	}
	if task.Status != VideoTaskSucceeded || task.StorageDeletedAt != nil || task.StorageKey == nil {
		return "", ErrVideoTaskNotFound
	}
	if s.contentDeliveryEnabled() {
		return s.contentLink(task)
	}
	url, err := s.uploader.DownloadURL(ctx, *task.StorageKey)
	if err != nil || url != "" {
		return url, err
	}
	view := s.View(task)
	if view.Video != nil {
		return view.Video.URL, nil
	}
	return "", ErrVideoTaskNotFound
}
func (s *VideoTaskService) Cancel(ctx context.Context, owner VideoTaskOwner, id string) (*VideoTaskView, error) {
	if _, err := s.loadOwnedTask(ctx, owner, id); err != nil {
		return nil, err
	}
	// No built-in adapter supports a confirmed upstream cancel. A local-only
	// cancellation would release the slot/funds while the upstream keeps billing.
	return nil, ErrVideoTaskNotCancelable
}
func (s *VideoTaskService) List(ctx context.Context, owner VideoTaskOwner, limit int) ([]*VideoTaskView, error) {
	tasks, err := s.repo.ListByUser(ctx, owner, limit)
	if err != nil {
		return nil, err
	}
	views := make([]*VideoTaskView, 0, len(tasks))
	for _, task := range tasks {
		views = append(views, s.View(task))
	}
	return views, nil
}
func (s *VideoTaskService) RetryStorage(ctx context.Context, owner VideoTaskOwner, id string) (out *QueryOutcome, err error) {
	if _, ok := s.repo.(VideoTaskOperationsRepository); ok {
		task, err := s.loadOwnedTask(ctx, owner, id)
		if err != nil {
			return nil, err
		}
		if task.WorkPhase != VideoWorkStorage && task.PendingSettlement == nil {
			return nil, ErrVideoRetryNotApplicable
		}
		return &QueryOutcome{View: s.View(task)}, nil
	}
	return s.retryStorage(ctx, owner, id)
}

func (s *VideoTaskService) retryStorage(ctx context.Context, owner VideoTaskOwner, id string) (out *QueryOutcome, err error) {
	if !s.Enabled() {
		return nil, ErrVideoStorageUnavailable
	}
	task, err := s.loadOwnedTask(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	if task.PendingSettlement != nil {
		return s.Get(ctx, owner, id)
	}
	if (task.Status != VideoTaskFailed && task.WorkPhase != VideoWorkStorage) || task.UpstreamVideoURL == nil || *task.UpstreamVideoURL == "" {
		return nil, ErrVideoRetryNotApplicable
	}
	if time.Now().After(task.ExpiresAt) {
		return nil, ErrVideoRetryNotApplicable
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()
	claimed, err := s.acquire(ctx, task)
	if err != nil {
		return nil, err
	}
	if !claimed {
		return &QueryOutcome{View: s.View(task)}, nil
	}
	defer func() {
		if out == nil || out.Settlement == nil {
			s.finishWorkAttempt(ctx, task, err)
			_ = s.ReleaseSettlementClaim(ctx, task)
		}
	}()
	token := task.ClaimToken
	fresh, err := s.loadOwnedTask(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	task = fresh
	task.ClaimToken = token
	if task.Status == VideoTaskSucceeded || task.Status == VideoTaskExpired || task.Status == VideoTaskCanceled {
		return &QueryOutcome{View: s.View(task)}, nil
	}
	account, err := s.accounts.GetByID(ctx, task.AccountID)
	if err != nil || account == nil {
		if task.BillingSnapshot == nil || (task.PendingSettlement == nil && (task.UpstreamVideoURL == nil || *task.UpstreamVideoURL == "")) {
			return nil, ErrVideoTaskAccountGone
		}
		account = &Account{ID: task.AccountID, Type: task.BillingSnapshot.AccountType}
	}
	if pending := task.PendingSettlement; pending != nil {
		return &QueryOutcome{View: s.View(task), Settlement: &VideoSettlement{Task: task, Account: account, Cost: pending.Cost, Completion: pending.Completion}}, nil
	}
	if task.UpstreamVideoURL == nil || *task.UpstreamVideoURL == "" {
		return nil, ErrVideoRetryNotApplicable
	}
	result := &VideoResult{UpstreamURL: *task.UpstreamVideoURL, DurationSec: task.EstimatedDurationSec, Resolution: task.EstimatedResolution}
	if task.DurationSeconds != nil {
		result.DurationSec = *task.DurationSeconds
	}
	if task.Resolution != nil {
		result.Resolution = *task.Resolution
	}
	// Refresh upstream metadata when possible, preserving saved URL on transient failures.
	if err := validateVideoTaskAccountBinding(account, task.AdapterSnapshot); err != nil {
		return nil, err
	}
	account = videoAccountWithSnapshot(account, task.AdapterSnapshot)
	if provider, ok := videoProviderForAccount(account, task.Protocol); ok && len(account.Credentials) > 0 {
		p, e := provider.Query(ctx, newVideoRuntime(account, s.upstream), task.ProviderTaskID)
		if task.Protocol == VideoProtocolOpenAIVideo && (e != nil || p.Status != VideoTaskSucceeded || p.Result == nil) {
			return nil, ErrVideoTaskUnavailable
		}
		if e == nil && p.Status == VideoTaskSucceeded && p.Result != nil {
			result = p.Result
		}
	} else if task.Protocol == VideoProtocolOpenAIVideo {
		return nil, ErrVideoTaskAccountGone
	}
	return s.settle(ctx, task, account, VideoProgress{Status: VideoTaskSucceeded, Result: result})
}
