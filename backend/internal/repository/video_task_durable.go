package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

var _ service.DurableVideoTaskRepository = (*videoTaskRepository)(nil)

func (r *videoTaskRepository) MarkSubmissionUncertain(ctx context.Context, id string) error {
	res, err := r.sql.ExecContext(ctx, `UPDATE video_tasks SET status='processing', work_phase='review',work_error='VIDEO_SUBMIT_OUTCOME_UNKNOWN',
		error='{"code":"VIDEO_SUBMIT_OUTCOME_UNKNOWN","message":"Upstream submission may have been accepted; the task id was not returned. Contact support with this task id."}'::jsonb
		WHERE task_id=$1 AND status='queued' AND provider_task_id=''`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return service.ErrVideoTaskUnavailable
	}
	return nil
}

func marshalVideoSnapshot(snapshot *service.VideoBillingSnapshot) any {
	if snapshot == nil {
		return nil
	}
	b, _ := json.Marshal(snapshot)
	return json.RawMessage(b)
}

func marshalVideoAdapterData(value any) any {
	b, err := json.Marshal(value)
	if err != nil || string(b) == "null" {
		return nil
	}
	return json.RawMessage(b)
}

func (r *videoTaskRepository) CreateGuarded(ctx context.Context, task *service.VideoTask, userLimit, accountLimit int) (*service.VideoTask, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared(hashtextextended('video-storage-settings',0))`); err != nil {
		return nil, err
	}
	var account service.Account
	var credentials []byte
	if err := tx.QueryRowContext(ctx, `SELECT platform,type,proxy_id,credentials FROM accounts WHERE id=$1 AND deleted_at IS NULL FOR SHARE`, task.AccountID).Scan(&account.Platform, &account.Type, &account.ProxyID, &credentials); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(credentials, &account.Credentials); err != nil {
		return nil, err
	}
	fingerprint, err := service.VideoAccountFingerprint(&account)
	if err != nil {
		return nil, err
	}
	if task.ExpectedAccountFingerprint != "" && task.ExpectedAccountFingerprint != fingerprint {
		return nil, service.ErrVideoTaskAccountGone
	}
	// Stable lock ordering serializes quota checks and idempotent creates across
	// application instances, without holding a transaction during upstream I/O.
	for _, lock := range []string{fmt.Sprintf("video-user:%d", task.UserID), fmt.Sprintf("video-account:%d", task.AccountID)} {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, lock); err != nil {
			return nil, err
		}
	}
	repo := &videoTaskRepository{sql: tx}
	if task.IdempotencyKey != nil {
		existing, err := repo.FindByIdempotencyKey(ctx, task.APIKeyID, *task.IdempotencyKey)
		if err == nil {
			var a, b any
			_ = json.Unmarshal(existing.RequestPayload, &a)
			_ = json.Unmarshal(task.RequestPayload, &b)
			left, _ := json.Marshal(a)
			right, _ := json.Marshal(b)
			if string(left) != string(right) {
				return nil, service.ErrVideoIdempotencyConflict
			}
			return existing, nil
		}
		if !errors.Is(err, service.ErrVideoTaskNotFound) {
			return nil, err
		}
	}
	if userLimit > 0 {
		n, err := repo.CountInflight(ctx, task.UserID)
		if err != nil {
			return nil, err
		}
		if n >= userLimit {
			return nil, service.ErrVideoTaskTooManyInflight
		}
	}
	if accountLimit > 0 {
		n, err := repo.CountInflightByAccount(ctx, task.AccountID)
		if err != nil {
			return nil, err
		}
		if n >= accountLimit {
			return nil, service.ErrVideoAccountBusy
		}
	}
	if task.BillingSnapshot != nil && task.HoldAmount != nil && *task.HoldAmount > 0 {
		// Billing increments subscription before key windows. Use the same row-lock
		// ordering here to avoid a create-versus-settlement deadlock.
		if id := task.BillingSnapshot.SubscriptionID; id != nil {
			var lockedID int64
			if err := tx.QueryRowContext(ctx, `SELECT id FROM user_subscriptions WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, *id).Scan(&lockedID); err != nil {
				return nil, err
			}
		}
		if task.BillingSnapshot.ReserveBalance {
			_, err := reserveUsageBillingBatchImageBalance(ctx, tx, &service.BatchImageBalanceHoldCommand{UserID: task.UserID, HoldAmount: *task.HoldAmount})
			if err != nil {
				if errors.Is(err, service.ErrBatchImageInsufficientBalance) {
					return nil, service.ErrVideoInsufficientBalance
				}
				return nil, err
			}
			task.HoldID = &task.TaskID
		}
		// Lock the key while comparing its remaining lifetime quota with other
		// accepted video reservations. Zero means unlimited, never the default 5.
		var quota, used, limit5h, limit1d, limit7d, used5h, used1d, used7d float64
		if err := tx.QueryRowContext(ctx, `SELECT quota, quota_used, rate_limit_5h, rate_limit_1d, rate_limit_7d,
			CASE WHEN window_5h_start IS NULL OR window_5h_start+INTERVAL '5 hours'<=NOW() THEN 0 ELSE usage_5h END,
			CASE WHEN window_1d_start IS NULL OR window_1d_start+INTERVAL '1 day'<=NOW() THEN 0 ELSE usage_1d END,
			CASE WHEN window_7d_start IS NULL OR window_7d_start+INTERVAL '7 days'<=NOW() THEN 0 ELSE usage_7d END
			FROM api_keys WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, task.APIKeyID).Scan(&quota, &used, &limit5h, &limit1d, &limit7d, &used5h, &used1d, &used7d); err != nil {
			return nil, err
		}
		var pending float64
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(hold_amount),0) FROM video_tasks WHERE api_key_id=$1 AND (status IN ('queued','processing') OR (status='failed' AND upstream_video_url IS NOT NULL))`, task.APIKeyID).Scan(&pending); err != nil {
			return nil, err
		}
		if !task.BillingSnapshot.SimpleMode && quota > 0 && used+pending+*task.HoldAmount > quota {
			return nil, service.ErrVideoInsufficientQuota
		}
		if !task.BillingSnapshot.SimpleMode || task.BillingSnapshot.SimpleModeKeyRateLimit {
			for _, window := range []struct{ limit, used float64 }{{limit5h, used5h}, {limit1d, used1d}, {limit7d, used7d}} {
				if window.limit > 0 && window.used+pending+*task.HoldAmount > window.limit {
					return nil, service.ErrVideoInsufficientQuota
				}
			}
		}
		if id := task.BillingSnapshot.SubscriptionID; id != nil {
			var daily, weekly, monthly float64
			if err := tx.QueryRowContext(ctx, `SELECT daily_usage_usd, weekly_usage_usd, monthly_usage_usd FROM user_subscriptions WHERE id=$1 AND deleted_at IS NULL AND status='active' AND expires_at>NOW() FOR UPDATE`, *id).Scan(&daily, &weekly, &monthly); err != nil {
				return nil, err
			}
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(hold_amount),0) FROM video_tasks WHERE billing_snapshot->>'SubscriptionID'=$1 AND (status IN ('queued','processing') OR (status='failed' AND upstream_video_url IS NOT NULL))`, fmt.Sprint(*id)).Scan(&pending); err != nil {
				return nil, err
			}
			g := task.BillingSnapshot.Group
			if g != nil {
				for _, v := range []struct {
					limit *float64
					used  float64
				}{{g.DailyLimitUSD, daily}, {g.WeeklyLimitUSD, weekly}, {g.MonthlyLimitUSD, monthly}} {
					if v.limit != nil && v.used+pending+*task.HoldAmount > *v.limit {
						return nil, service.ErrVideoInsufficientQuota
					}
				}
			}
		}
	}
	created, err := repo.Create(ctx, task)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return created, nil
}

func (r *videoTaskRepository) ClaimProcessing(ctx context.Context, id, token string) (bool, error) {
	res, err := r.sql.ExecContext(ctx, `UPDATE video_tasks SET billing_claimed_at=NOW(), claim_token=$2, last_polled_at=NOW()
		WHERE task_id=$1 AND (status IN ('queued','processing') OR (status='failed' AND upstream_video_url IS NOT NULL))
		AND work_phase<>'review' AND next_attempt_at<=NOW()
		AND (billing_claimed_at IS NULL OR billing_claimed_at < NOW()-INTERVAL '10 minutes')`, id, token)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (r *videoTaskRepository) ReleaseProcessing(ctx context.Context, id, token string) error {
	_, err := r.sql.ExecContext(ctx, `UPDATE video_tasks SET billing_claimed_at=NULL, claim_token=NULL WHERE task_id=$1 AND claim_token=$2`, id, token)
	return err
}

func (r *videoTaskRepository) SaveProgress(ctx context.Context, task *service.VideoTask, progress int, raw json.RawMessage) error {
	if !json.Valid(raw) {
		raw = json.RawMessage(`{}`)
	}
	res, err := r.sql.ExecContext(ctx, `UPDATE video_tasks SET progress=$2, upstream_response=$3 WHERE task_id=$1 AND claim_token=$4 AND status IN ('queued','processing','failed')`, task.TaskID, max(0, min(99, progress)), raw, task.ClaimToken)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return service.ErrVideoTaskUnavailable
	}
	return nil
}

func (r *videoTaskRepository) SaveSettlement(ctx context.Context, task *service.VideoTask, settlement *service.VideoSettlement) error {
	pending := &service.VideoPendingSettlement{Cost: settlement.Cost, Completion: settlement.Completion}
	b, err := json.Marshal(pending)
	if err != nil {
		return err
	}
	rows, err := r.sql.QueryContext(ctx, `UPDATE video_tasks SET settlement=COALESCE(settlement,$3), status='processing',
		work_phase='settlement',retry_count=0,next_attempt_at=NOW(),work_error='',
		storage_key=CASE WHEN settlement IS NULL THEN NULLIF($4,'') ELSE storage_key END,
		stored_at=CASE WHEN settlement IS NULL AND $4<>'' THEN COALESCE(stored_at,NOW()) ELSE stored_at END
		WHERE task_id=$1 AND claim_token=$2 RETURNING settlement`, task.TaskID, task.ClaimToken, json.RawMessage(b), settlement.Completion.StorageKey)
	if err != nil {
		return err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return err
		}
		return service.ErrVideoTaskUnavailable
	}
	var stored []byte
	if err := rows.Scan(&stored); err != nil {
		return err
	}
	if err := json.Unmarshal(stored, &task.PendingSettlement); err != nil {
		return err
	}
	if task.PendingSettlement == nil || task.PendingSettlement.Cost == nil {
		return service.ErrVideoTaskUnavailable
	}
	return nil
}

func (r *videoTaskRepository) SaveOutputMetadata(ctx context.Context, task *service.VideoTask, result *service.VideoResult) error {
	res, err := r.sql.ExecContext(ctx, `UPDATE video_tasks SET upstream_video_url=$3, duration_seconds=$4, resolution=$5,
		work_phase='storage',next_attempt_at=CASE WHEN work_phase='storage' THEN next_attempt_at ELSE NOW() END,
		retry_count=CASE WHEN work_phase='storage' THEN retry_count ELSE 0 END
		WHERE task_id=$1 AND claim_token=$2 AND settlement IS NULL`, task.TaskID, task.ClaimToken, result.UpstreamURL, result.DurationSec, result.Resolution)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return service.ErrVideoTaskUnavailable
	}
	return nil
}

func (r *videoTaskRepository) MarkStorageFailedClaimed(ctx context.Context, task *service.VideoTask, upstreamURL, message string) error {
	payload, err := json.Marshal(map[string]string{"code": "VIDEO_STORAGE_FAILED", "message": message})
	if err != nil {
		return err
	}
	res, err := r.sql.ExecContext(ctx, `UPDATE video_tasks SET status='failed', error=$3,
		http_status=502, upstream_video_url=$4, completed_at=NOW()
		WHERE task_id=$1 AND claim_token=$2 AND status IN ('queued','processing','failed') AND settlement IS NULL`,
		task.TaskID, task.ClaimToken, json.RawMessage(payload), upstreamURL)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return service.ErrVideoTaskUnavailable
	}
	return nil
}

func (r *videoTaskRepository) FinishProcessing(ctx context.Context, task *service.VideoTask, status service.VideoTaskStatus, failure *service.VideoError) error {
	if status != service.VideoTaskExpired && status != service.VideoTaskFailed {
		return service.ErrVideoTaskUnavailable
	}
	var payload any
	if failure != nil {
		b, err := json.Marshal(failure)
		if err != nil {
			return err
		}
		payload = json.RawMessage(b)
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE video_tasks SET status=$3, error=$4, http_status=502, completed_at=NOW(),
		upstream_video_url=NULL, billing_claimed_at=NULL, claim_token=NULL
		WHERE task_id=$1 AND claim_token=$2 AND settlement IS NULL AND status IN ('queued','processing','failed')`, task.TaskID, task.ClaimToken, string(status), payload)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return service.ErrVideoTaskUnavailable
	}
	if err := releaseVideoBalanceHold(ctx, tx, task.TaskID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *videoTaskRepository) ListPending(ctx context.Context, limit int) ([]*service.VideoTask, error) {
	rows, err := r.sql.QueryContext(ctx, `SELECT `+videoTaskColumns+` FROM video_tasks
		WHERE ((status='processing' AND provider_task_id<>'') OR (status='failed' AND upstream_video_url IS NOT NULL))
		AND (expires_at>NOW() OR settlement IS NOT NULL)
		AND (last_polled_at IS NULL OR last_polled_at<NOW()-INTERVAL '10 seconds')
		AND (billing_claimed_at IS NULL OR billing_claimed_at<NOW()-INTERVAL '10 minutes')
		ORDER BY last_polled_at NULLS FIRST,id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []*service.VideoTask
	for rows.Next() {
		task, err := scanVideoTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

// Refund the reservation under the same transaction as the terminal state or
// charge. A null hold_id is the durable, idempotent marker that it was consumed.
func releaseVideoBalanceHold(ctx context.Context, tx *sql.Tx, id string) error {
	var userID int64
	var amount sql.NullFloat64
	var hold sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT user_id,hold_amount,hold_id FROM video_tasks WHERE task_id=$1 FOR UPDATE`, id).Scan(&userID, &amount, &hold); err != nil {
		return err
	}
	if !hold.Valid || hold.String == "" {
		return nil
	}
	if !amount.Valid || amount.Float64 <= 0 {
		return errors.New("video balance hold has no positive amount")
	}
	// Video holds are created directly in CreateGuarded, without a batch-image
	// dedup claim. The batch-image release helper would silently skip this refund.
	// The video row lock and hold_id marker make this release idempotent; the
	// user balance update and marker clear must commit in the same transaction.
	var balance float64
	err := tx.QueryRowContext(ctx, `UPDATE users SET balance=balance+$1,
		frozen_balance=COALESCE(frozen_balance,0)-$1, updated_at=NOW()
		WHERE id=$2 AND deleted_at IS NULL AND COALESCE(frozen_balance,0)>=$1
		RETURNING balance`, amount.Float64, userID).Scan(&balance)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("video frozen balance is insufficient or user is unavailable")
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE video_tasks SET hold_id=NULL WHERE task_id=$1`, id)
	return err
}

func (r *videoTaskRepository) finishUnbilled(ctx context.Context, id, query string, args ...any) error {
	if r.db == nil {
		_, err := r.sql.ExecContext(ctx, query, args...)
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		if err := releaseVideoBalanceHold(ctx, tx, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func prepareVideoTaskBilling(ctx context.Context, tx *sql.Tx, cmd *service.UsageBillingCommand) error {
	var payload []byte
	var userID, keyID int64
	if err := tx.QueryRowContext(ctx, `SELECT settlement,user_id,api_key_id FROM video_tasks WHERE task_id=$1 FOR UPDATE`, cmd.VideoTaskID).Scan(&payload, &userID, &keyID); err != nil {
		return err
	}
	if userID != cmd.UserID || keyID != cmd.APIKeyID {
		return service.ErrUsageBillingRequestConflict
	}
	var pending service.VideoPendingSettlement
	if err := json.Unmarshal(payload, &pending); err != nil {
		return err
	}
	if pending.Cost == nil || service.QuantizeUsageBillingAmount(pending.Completion.ActualCost) != service.QuantizeUsageBillingAmount(cmd.BalanceCost+cmd.SubscriptionCost) {
		return service.ErrUsageBillingRequestConflict
	}
	return releaseVideoBalanceHold(ctx, tx, cmd.VideoTaskID)
}

func completeBilledVideoTask(ctx context.Context, tx *sql.Tx, id string) error {
	var raw []byte
	if err := tx.QueryRowContext(ctx, `SELECT settlement FROM video_tasks WHERE task_id=$1`, id).Scan(&raw); err != nil {
		return err
	}
	var pending service.VideoPendingSettlement
	if err := json.Unmarshal(raw, &pending); err != nil {
		return err
	}
	return (&videoTaskRepository{sql: tx}).Complete(ctx, id, pending.Completion)
}
