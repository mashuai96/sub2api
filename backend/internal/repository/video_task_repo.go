package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// videoTaskColumns 是所有查询共用的列清单，必须与 scanVideoTask 的扫描顺序一致。
const videoTaskColumns = `
	id, task_id, user_id, api_key_id, group_id, account_id,
	protocol, model, upstream_model, provider_task_id, status, progress,
	request_payload, pricing_mode, estimated_resolution, estimated_duration_sec,
	billing_claimed_at, result, error, http_status, duration_seconds, resolution,
	moderated, storage_key, stored_at, upstream_video_url, storage_deleted_at,
	hold_amount, actual_cost, currency, hold_id,
	idempotency_key, attempts, created_at, submitted_at, completed_at, expires_at,
	billing_snapshot, settlement, work_phase, retry_count, next_attempt_at, work_error, adapter_snapshot, translation_trace`

type videoTaskRepository struct {
	sql sqlExecutor
	db  *sql.DB
}

// NewVideoTaskRepository 创建异步视频任务仓储。
// 直接用原生 SQL 而不是 ent：video_tasks 只被本模块读写，
// 引入 ent 会带来大量生成代码，收益不足以抵消维护成本。
func NewVideoTaskRepository(sqlDB *sql.DB) service.VideoTaskRepository {
	return &videoTaskRepository{sql: sqlDB, db: sqlDB}
}

func (r *videoTaskRepository) Create(ctx context.Context, task *service.VideoTask) (*service.VideoTask, error) {
	if task == nil {
		return nil, errors.New("video task is required")
	}
	payload := task.RequestPayload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	query := `
		INSERT INTO video_tasks (
			task_id, user_id, api_key_id, group_id, account_id, protocol, model,
			upstream_model, provider_task_id, status, progress, request_payload,
			pricing_mode, estimated_resolution, estimated_duration_sec,
			hold_amount, currency, hold_id, idempotency_key, attempts, expires_at, billing_snapshot, adapter_snapshot, translation_trace
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24)
		RETURNING ` + videoTaskColumns

	rows, err := r.sql.QueryContext(ctx, query,
		task.TaskID, task.UserID, task.APIKeyID, task.GroupID, task.AccountID,
		task.Protocol, task.Model, task.UpstreamModel, task.ProviderTaskID,
		string(task.Status), task.Progress, payload,
		string(task.PricingMode), videoTaskNullString(task.EstimatedResolution), videoTaskNullInt(task.EstimatedDurationSec),
		task.HoldAmount, firstNonEmptyStr(task.Currency, "USD"), task.HoldID,
		task.IdempotencyKey, task.Attempts, task.ExpiresAt, marshalVideoSnapshot(task.BillingSnapshot),
		marshalVideoAdapterData(task.AdapterSnapshot), marshalVideoAdapterData(task.TranslationTrace),
	)
	if err != nil {
		return nil, fmt.Errorf("insert video task: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("insert video task: %w", err)
		}
		return nil, errors.New("insert video task: no row returned")
	}
	return scanVideoTask(rows)
}

func (r *videoTaskRepository) GetByTaskID(ctx context.Context, taskID string) (*service.VideoTask, error) {
	query := `SELECT ` + videoTaskColumns + ` FROM video_tasks WHERE task_id = $1`
	rows, err := r.sql.QueryContext(ctx, query, taskID)
	if err != nil {
		return nil, fmt.Errorf("get video task: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("get video task: %w", err)
		}
		return nil, service.ErrVideoTaskNotFound
	}
	return scanVideoTask(rows)
}

func (r *videoTaskRepository) FindByIdempotencyKey(ctx context.Context, apiKeyID int64, key string) (*service.VideoTask, error) {
	if key == "" {
		return nil, service.ErrVideoTaskNotFound
	}
	query := `SELECT ` + videoTaskColumns + `
		FROM video_tasks WHERE api_key_id = $1 AND idempotency_key = $2
		ORDER BY id DESC LIMIT 1`
	rows, err := r.sql.QueryContext(ctx, query, apiKeyID, key)
	if err != nil {
		return nil, fmt.Errorf("find video task by idempotency key: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("find video task by idempotency key: %w", err)
		}
		return nil, service.ErrVideoTaskNotFound
	}
	return scanVideoTask(rows)
}

func (r *videoTaskRepository) MarkSubmitted(ctx context.Context, taskID, providerTaskID, upstreamModel string, raw json.RawMessage) error {
	if taskID == "" || providerTaskID == "" {
		return service.ErrVideoTaskUnavailable
	}
	// 只在仍为空时写入：并发场景下第二个提交不会覆盖第一个的 ID，
	// 从而保证"同一个任务永远只对应一个上游任务"。
	query := `
		UPDATE video_tasks
		SET provider_task_id = $2,
		    upstream_model = CASE WHEN $3 <> '' THEN $3 ELSE upstream_model END,
		    status = 'processing', work_phase='poll', retry_count=0, next_attempt_at=NOW(), work_error='',
		    submitted_at = COALESCE(submitted_at, NOW()), upstream_response = $4
		WHERE task_id = $1 AND provider_task_id = '' AND status IN ('queued','processing')`
	if !json.Valid(raw) {
		raw = json.RawMessage(`{}`)
	}
	res, err := r.sql.ExecContext(ctx, query, taskID, providerTaskID, upstreamModel, raw)
	if err != nil {
		return fmt.Errorf("mark video task submitted: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		stored, err := r.GetByTaskID(ctx, taskID)
		if err != nil {
			return err
		}
		if stored.ProviderTaskID != providerTaskID || stored.Status != service.VideoTaskProcessing {
			return service.ErrVideoTaskUnavailable
		}
	}
	return nil
}

func (r *videoTaskRepository) ClaimBilling(ctx context.Context, taskID string) (bool, error) {
	query := `
		UPDATE video_tasks
		SET billing_claimed_at = NOW()
		WHERE task_id = $1 AND status IN ('queued','processing','failed')
		AND (billing_claimed_at IS NULL OR billing_claimed_at < NOW()-INTERVAL '10 minutes')`
	res, err := r.sql.ExecContext(ctx, query, taskID)
	if err != nil {
		return false, fmt.Errorf("claim video task billing: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("claim video task billing: %w", err)
	}
	return affected > 0, nil
}

func (r *videoTaskRepository) ReleaseBillingClaim(ctx context.Context, taskID string) error {
	query := `UPDATE video_tasks SET billing_claimed_at = NULL, claim_token = NULL WHERE task_id = $1`
	if _, err := r.sql.ExecContext(ctx, query, taskID); err != nil {
		return fmt.Errorf("release video task billing claim: %w", err)
	}
	return nil
}

func (r *videoTaskRepository) Complete(ctx context.Context, taskID string, update service.VideoTaskCompletion) error {
	result := update.Result
	if len(result) == 0 {
		result = json.RawMessage(`{}`)
	}
	httpStatus := update.HTTPStatus
	if httpStatus <= 0 {
		httpStatus = 200
	}
	query := `
		UPDATE video_tasks
		SET status = 'succeeded',
		    progress = 100,
		    result = $2,
		    http_status = $3,
		    duration_seconds = $4,
		    resolution = $5,
		    moderated = $6,
		    storage_key = NULLIF($7, ''),
		    stored_at = CASE WHEN $7 <> '' THEN NOW() ELSE stored_at END,
		    actual_cost = $8,
		    completed_at = COALESCE(completed_at, NOW()), error=NULL,
		    upstream_video_url=NULL, settlement=NULL, billing_claimed_at=NULL, claim_token=NULL
		WHERE task_id = $1 AND status IN ('queued','processing','failed')`
	_, err := r.sql.ExecContext(ctx, query,
		taskID, result, httpStatus,
		videoTaskNullInt(update.DurationSeconds),
		videoTaskNullString(update.Resolution),
		update.Moderated,
		update.StorageKey,
		update.ActualCost,
	)
	if err != nil {
		return fmt.Errorf("complete video task: %w", err)
	}
	return nil
}

func (r *videoTaskRepository) Fail(ctx context.Context, taskID, code, message string, httpStatus int) error {
	return r.FailWithError(ctx, taskID, service.VideoError{Code: firstNonEmptyStr(code, "video_task_failed"), Message: message}, httpStatus)
}

func (r *videoTaskRepository) FailWithError(ctx context.Context, taskID string, failure service.VideoError, httpStatus int) error {
	if httpStatus <= 0 {
		httpStatus = 502
	}
	payload, _ := json.Marshal(failure)
	query := `
		UPDATE video_tasks
		SET status = 'failed',
		    error = $2,
		    http_status = $3,
		    completed_at = NOW()
		WHERE task_id = $1 AND status IN ('queued','processing','failed') AND settlement IS NULL`
	if err := r.finishUnbilled(ctx, taskID, query, taskID, json.RawMessage(payload), httpStatus); err != nil {
		return fmt.Errorf("fail video task: %w", err)
	}
	return nil
}

func (r *videoTaskRepository) MarkExpired(ctx context.Context, taskID string) error {
	query := `
		UPDATE video_tasks
		SET status = 'expired',
		    completed_at = NOW()
		WHERE task_id = $1 AND status IN ('queued','processing','failed') AND settlement IS NULL
		AND work_phase<>'review' AND provider_task_id<>''
		AND (billing_claimed_at IS NULL OR billing_claimed_at < NOW()-INTERVAL '10 minutes')`
	if err := r.finishUnbilled(ctx, taskID, query, taskID); err != nil {
		return fmt.Errorf("mark video task expired: %w", err)
	}
	return nil
}

func (r *videoTaskRepository) MarkCanceled(ctx context.Context, taskID string) error {
	query := `
		UPDATE video_tasks
		SET status = 'canceled',
		    completed_at = NOW()
		WHERE task_id = $1 AND status = 'queued' AND provider_task_id='' AND settlement IS NULL`
	if err := r.finishUnbilled(ctx, taskID, query, taskID); err != nil {
		return fmt.Errorf("cancel video task: %w", err)
	}
	return nil
}

func (r *videoTaskRepository) ListByUser(ctx context.Context, owner service.VideoTaskOwner, limit int) ([]*service.VideoTask, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	query := `SELECT ` + videoTaskColumns + `
		FROM video_tasks
		WHERE user_id = $1 AND api_key_id = $2
		ORDER BY created_at DESC
		LIMIT $3`
	rows, err := r.sql.QueryContext(ctx, query, owner.UserID, owner.APIKeyID, limit)
	if err != nil {
		return nil, fmt.Errorf("list video tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []*service.VideoTask
	for rows.Next() {
		task, err := scanVideoTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list video tasks: %w", err)
	}
	return out, nil
}

func (r *videoTaskRepository) MarkStorageFailed(ctx context.Context, taskID, upstreamURL, message string) error {
	payload, _ := json.Marshal(map[string]string{
		"code":    "VIDEO_STORAGE_FAILED",
		"message": message,
	})
	query := `
		UPDATE video_tasks
		SET status = 'failed',
		    error = $2,
		    http_status = 502,
		    upstream_video_url = $3,
		    completed_at = NOW()
		WHERE task_id = $1 AND status IN ('queued','processing','failed') AND settlement IS NULL`
	if _, err := r.sql.ExecContext(ctx, query, taskID, json.RawMessage(payload), upstreamURL); err != nil {
		return fmt.Errorf("mark video task storage failed: %w", err)
	}
	return nil
}

func (r *videoTaskRepository) ListStorableExpired(ctx context.Context, olderThan time.Time, limit int) ([]*service.VideoTask, error) {
	if limit <= 0 {
		limit = 100
	}
	query := `SELECT ` + videoTaskColumns + `
		FROM video_tasks
		WHERE storage_key <> ''
		  AND storage_deleted_at IS NULL
		  AND status = 'succeeded'
		  AND stored_at < $1
		ORDER BY stored_at ASC
		LIMIT $2`
	rows, err := r.sql.QueryContext(ctx, query, olderThan, limit)
	if err != nil {
		return nil, fmt.Errorf("list storable expired video tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []*service.VideoTask
	for rows.Next() {
		task, err := scanVideoTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list storable expired video tasks: %w", err)
	}
	return out, nil
}

func (r *videoTaskRepository) MarkStorageDeleted(ctx context.Context, taskID string) error {
	query := `UPDATE video_tasks SET storage_deleted_at = NOW() WHERE task_id = $1`
	if _, err := r.sql.ExecContext(ctx, query, taskID); err != nil {
		return fmt.Errorf("mark video task storage deleted: %w", err)
	}
	return nil
}

func (r *videoTaskRepository) SetUpstreamVideoURL(ctx context.Context, taskID, upstreamURL string) error {
	query := `UPDATE video_tasks SET upstream_video_url = $2 WHERE task_id = $1`
	if _, err := r.sql.ExecContext(ctx, query, taskID, upstreamURL); err != nil {
		return fmt.Errorf("set video task upstream url: %w", err)
	}
	return nil
}

func (r *videoTaskRepository) CountInflightByAccount(ctx context.Context, accountID int64) (int, error) {
	query := `
		SELECT COUNT(*) FROM video_tasks
		WHERE account_id = $1 AND (status IN ('queued','processing') OR (status='failed' AND upstream_video_url IS NOT NULL))`
	rows, err := r.sql.QueryContext(ctx, query, accountID)
	if err != nil {
		return 0, fmt.Errorf("count account inflight video tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return 0, rows.Err()
	}
	var count int
	if err := rows.Scan(&count); err != nil {
		return 0, fmt.Errorf("count account inflight video tasks: %w", err)
	}
	return count, nil
}

func (r *videoTaskRepository) CountInflight(ctx context.Context, userID int64) (int, error) {
	query := `
		SELECT COUNT(*) FROM video_tasks
		WHERE user_id = $1 AND (status IN ('queued','processing') OR (status='failed' AND upstream_video_url IS NOT NULL))`
	rows, err := r.sql.QueryContext(ctx, query, userID)
	if err != nil {
		return 0, fmt.Errorf("count inflight video tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return 0, rows.Err()
	}
	var count int
	if err := rows.Scan(&count); err != nil {
		return 0, fmt.Errorf("count inflight video tasks: %w", err)
	}
	return count, nil
}

func (r *videoTaskRepository) ListExpired(ctx context.Context, limit int) ([]*service.VideoTask, error) {
	if limit <= 0 {
		limit = 100
	}
	query := `SELECT ` + videoTaskColumns + `
		FROM video_tasks
		WHERE (status IN ('queued','processing') OR (status='failed' AND upstream_video_url IS NOT NULL)) AND expires_at < NOW()
		AND settlement IS NULL AND work_phase<>'review' AND provider_task_id<>''
		AND (billing_claimed_at IS NULL OR billing_claimed_at < NOW()-INTERVAL '10 minutes')
		ORDER BY expires_at ASC
		LIMIT $1`
	rows, err := r.sql.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("list expired video tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []*service.VideoTask
	for rows.Next() {
		task, err := scanVideoTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list expired video tasks: %w", err)
	}
	return out, nil
}

// scanVideoTask 按 videoTaskColumns 的顺序扫描一行。
func scanVideoTask(rows *sql.Rows) (*service.VideoTask, error) {
	var (
		task             service.VideoTask
		groupID          sql.NullInt64
		status           string
		requestPayload   []byte
		pricingMode      string
		estimatedRes     sql.NullString
		estimatedDur     sql.NullInt64
		billingClaimedAt sql.NullTime
		result           []byte
		taskErr          []byte
		durationSeconds  sql.NullInt64
		resolution       sql.NullString
		storageKey       sql.NullString
		storedAt         sql.NullTime
		upstreamVideoURL sql.NullString
		storageDeletedAt sql.NullTime
		holdAmount       sql.NullFloat64
		actualCost       sql.NullFloat64
		holdID           sql.NullString
		idempotencyKey   sql.NullString
		submittedAt      sql.NullTime
		completedAt      sql.NullTime
		billingSnapshot  []byte
		settlement       []byte
		adapterSnapshot  []byte
		translationTrace []byte
	)
	err := rows.Scan(
		&task.ID, &task.TaskID, &task.UserID, &task.APIKeyID, &groupID, &task.AccountID,
		&task.Protocol, &task.Model, &task.UpstreamModel, &task.ProviderTaskID, &status, &task.Progress,
		&requestPayload, &pricingMode, &estimatedRes, &estimatedDur,
		&billingClaimedAt, &result, &taskErr, &task.HTTPStatus, &durationSeconds, &resolution,
		&task.Moderated, &storageKey, &storedAt, &upstreamVideoURL, &storageDeletedAt,
		&holdAmount, &actualCost, &task.Currency, &holdID,
		&idempotencyKey, &task.Attempts, &task.CreatedAt, &submittedAt, &completedAt, &task.ExpiresAt,
		&billingSnapshot, &settlement, &task.WorkPhase, &task.RetryCount, &task.NextAttemptAt, &task.WorkError,
		&adapterSnapshot, &translationTrace,
	)
	if err != nil {
		return nil, fmt.Errorf("scan video task: %w", err)
	}
	if len(billingSnapshot) > 0 {
		if err := json.Unmarshal(billingSnapshot, &task.BillingSnapshot); err != nil {
			return nil, err
		}
	}
	if len(adapterSnapshot) > 0 {
		if err := json.Unmarshal(adapterSnapshot, &task.AdapterSnapshot); err != nil {
			return nil, err
		}
	}
	if len(translationTrace) > 0 {
		if err := json.Unmarshal(translationTrace, &task.TranslationTrace); err != nil {
			return nil, err
		}
	}
	if len(settlement) > 0 {
		if err := json.Unmarshal(settlement, &task.PendingSettlement); err != nil {
			return nil, err
		}
	}

	if groupID.Valid {
		v := groupID.Int64
		task.GroupID = &v
	}
	task.Status = service.VideoTaskStatus(status)
	task.PricingMode = service.NormalizeVideoPricingMode(pricingMode)
	if len(requestPayload) > 0 {
		task.RequestPayload = json.RawMessage(requestPayload)
	}
	if estimatedRes.Valid {
		task.EstimatedResolution = estimatedRes.String
	}
	if estimatedDur.Valid {
		task.EstimatedDurationSec = int(estimatedDur.Int64)
	}
	if billingClaimedAt.Valid {
		t := billingClaimedAt.Time
		task.BillingClaimedAt = &t
	}
	if len(result) > 0 {
		task.Result = json.RawMessage(result)
	}
	if len(taskErr) > 0 {
		task.Error = json.RawMessage(taskErr)
	}
	if durationSeconds.Valid {
		v := int(durationSeconds.Int64)
		task.DurationSeconds = &v
	}
	if resolution.Valid {
		v := resolution.String
		task.Resolution = &v
	}
	if storageKey.Valid {
		v := storageKey.String
		task.StorageKey = &v
	}
	if storedAt.Valid {
		t := storedAt.Time
		task.StoredAt = &t
	}
	if upstreamVideoURL.Valid {
		v := upstreamVideoURL.String
		task.UpstreamVideoURL = &v
	}
	if storageDeletedAt.Valid {
		t := storageDeletedAt.Time
		task.StorageDeletedAt = &t
	}
	if holdAmount.Valid {
		v := holdAmount.Float64
		task.HoldAmount = &v
	}
	if actualCost.Valid {
		v := actualCost.Float64
		task.ActualCost = &v
	}
	if holdID.Valid {
		v := holdID.String
		task.HoldID = &v
	}
	if idempotencyKey.Valid {
		v := idempotencyKey.String
		task.IdempotencyKey = &v
	}
	if submittedAt.Valid {
		t := submittedAt.Time
		task.SubmittedAt = &t
	}
	if completedAt.Valid {
		t := completedAt.Time
		task.CompletedAt = &t
	}
	return &task, nil
}

func videoTaskNullString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func videoTaskNullInt(value int) any {
	if value == 0 {
		return nil
	}
	return value
}

func firstNonEmptyStr(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
