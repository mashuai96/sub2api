package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

var _ service.VideoTaskOperationsRepository = (*videoTaskRepository)(nil)

func (r *videoTaskRepository) ListWork(ctx context.Context, phase string, limit int) ([]*service.VideoTask, error) {
	// Crashed or indeterminate submissions need reconciliation, never resubmission.
	if phase == service.VideoWorkPoll {
		if _, err := r.sql.ExecContext(ctx, `UPDATE video_tasks SET status='processing',work_phase='review',work_error='VIDEO_SUBMIT_OUTCOME_UNKNOWN'
    WHERE status IN ('queued','processing') AND provider_task_id='' AND created_at<NOW()-INTERVAL '3 minutes' AND work_phase<>'review'`); err != nil {
			return nil, err
		}
	}
	rows, err := r.sql.QueryContext(ctx, `SELECT `+videoTaskColumns+` FROM video_tasks
  WHERE work_phase=$1 AND next_attempt_at<=NOW() AND
  ((status='processing' AND provider_task_id<>'') OR (status='failed' AND upstream_video_url IS NOT NULL))
  AND (expires_at>NOW() OR settlement IS NOT NULL)
  AND (billing_claimed_at IS NULL OR billing_claimed_at<NOW()-INTERVAL '10 minutes')
  ORDER BY next_attempt_at,id LIMIT $2`, phase, max(1, min(100, limit)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*service.VideoTask{}
	for rows.Next() {
		task, err := scanVideoTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, task)
	}
	return out, rows.Err()
}

func (r *videoTaskRepository) FinishWorkAttempt(ctx context.Context, task *service.VideoTask, cause error) error {
	delay := 10 * time.Second
	count := 0
	diagnostic := ""
	phase := task.WorkPhase
	if cause != nil {
		count = task.RetryCount + 1
		delay = service.VideoRetryDelay(count)
		// Do not store upstream URLs, headers or credentials in admin-facing diagnostics.
		diagnostic = "VIDEO_" + map[string]string{"poll": "POLL", "storage": "STORAGE", "settlement": "SETTLEMENT"}[phase] + "_RETRY"
		if count >= 8 && phase != service.VideoWorkPoll {
			phase = service.VideoWorkReview
		}
		var appErr *infraerrors.ApplicationError
		if errors.As(cause, &appErr) && (appErr.Reason == "VIDEO_PRICE_NOT_CONFIGURED" || appErr.Reason == "VIDEO_HOLD_EXCEEDED" || appErr.Reason == "VIDEO_RESULT_INVALID_RESOLUTION" || appErr.Reason == "VIDEO_ACCOUNT_BINDING_CHANGED") {
			phase = service.VideoWorkReview
			diagnostic = appErr.Reason
		}
	}
	_, err := r.sql.ExecContext(ctx, `UPDATE video_tasks SET retry_count=$3,work_error=$4,next_attempt_at=NOW()+($5*INTERVAL '1 second'),work_phase=$6
  WHERE task_id=$1 AND claim_token=$2 AND work_phase=$7 AND status IN ('queued','processing','failed')`,
		task.TaskID, task.ClaimToken, count, diagnostic, int(delay.Seconds()), phase, task.WorkPhase)
	return err
}

func (r *videoTaskRepository) ListAdmin(ctx context.Context, f service.VideoTaskFilter) ([]*service.VideoTask, int, error) {
	where := ` WHERE ($1='' OR work_phase=$1) AND ($2='' OR status=$2) AND ($3=0 OR account_id=$3)
  AND ($4='' OR task_id ILIKE '%'||$4||'%' OR model ILIKE '%'||$4||'%')`
	args := []any{f.Phase, f.Status, f.AccountID, f.Search}
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM video_tasks`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.sql.QueryContext(ctx, `SELECT `+videoTaskColumns+` FROM video_tasks`+where+` ORDER BY id DESC LIMIT $5 OFFSET $6`, append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	tasks := []*service.VideoTask{}
	for rows.Next() {
		task, err := scanVideoTask(rows)
		if err != nil {
			return nil, 0, err
		}
		tasks = append(tasks, task)
	}
	return tasks, total, rows.Err()
}

func (r *videoTaskRepository) ListActions(ctx context.Context, id string) ([]service.VideoTaskAction, error) {
	rows, err := r.sql.QueryContext(ctx, `SELECT id,task_id,actor_id,action,reason,provider_task_id,created_at FROM video_task_actions WHERE task_id=$1 ORDER BY id DESC LIMIT 100`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []service.VideoTaskAction{}
	for rows.Next() {
		var a service.VideoTaskAction
		if err := rows.Scan(&a.ID, &a.TaskID, &a.ActorID, &a.Action, &a.Reason, &a.ProviderTaskID, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *videoTaskRepository) ApplyAction(ctx context.Context, a service.VideoTaskAction) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status, phase, provider string
	var pending bool
	var upstream sql.NullString
	var claimed sql.NullTime
	var account int64
	err = tx.QueryRowContext(ctx, `SELECT status,work_phase,provider_task_id,settlement IS NOT NULL,upstream_video_url,billing_claimed_at,account_id FROM video_tasks WHERE task_id=$1 FOR UPDATE`, a.TaskID).
		Scan(&status, &phase, &provider, &pending, &upstream, &claimed, &account)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrVideoTaskNotFound
	}
	if err != nil {
		return err
	}
	if status == "succeeded" || status == "canceled" || status == "expired" || (status == "failed" && !upstream.Valid) ||
		(claimed.Valid && claimed.Time.After(time.Now().Add(-10*time.Minute))) {
		return service.ErrVideoRetryNotApplicable
	}
	switch a.Action {
	case "retry":
		if provider == "" {
			return service.ErrVideoRetryNotApplicable
		}
		phase = service.VideoWorkPoll
		if upstream.Valid {
			phase = service.VideoWorkStorage
		}
		if pending {
			phase = service.VideoWorkSettlement
		}
		_, err = tx.ExecContext(ctx, `UPDATE video_tasks SET work_phase=$2,next_attempt_at=NOW(),retry_count=0,work_error='',expires_at=GREATEST(expires_at,NOW()+INTERVAL '1 hour') WHERE task_id=$1`, a.TaskID, phase)
	case "attach_provider_task":
		if provider != "" || phase != service.VideoWorkReview || pending {
			return service.ErrVideoRetryNotApplicable
		}
		_, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, fmt.Sprintf("video-provider:%d:%s", account, a.ProviderTaskID))
		if err != nil {
			return err
		}
		var duplicate bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM video_tasks WHERE account_id=$1 AND provider_task_id=$2)`, account, a.ProviderTaskID).Scan(&duplicate); err != nil {
			return err
		}
		if duplicate {
			return service.ErrVideoIdempotencyConflict
		}
		_, err = tx.ExecContext(ctx, `UPDATE video_tasks SET provider_task_id=$2,work_phase='poll',status='processing',next_attempt_at=NOW(),retry_count=0,work_error='',error=NULL,expires_at=NOW()+INTERVAL '24 hours' WHERE task_id=$1`, a.TaskID, a.ProviderTaskID)
	case "resolve_without_charge":
		if phase != service.VideoWorkReview || pending {
			return service.ErrVideoRetryNotApplicable
		}
		if err = releaseVideoBalanceHold(ctx, tx, a.TaskID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE video_tasks SET status='failed',upstream_video_url=NULL,completed_at=NOW(),work_error='ADMIN_RESOLVED_WITHOUT_CHARGE',error='{"code":"VIDEO_GENERATION_FAILED"}'::jsonb WHERE task_id=$1`, a.TaskID)
	default:
		return service.ErrVideoRetryNotApplicable
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO video_task_actions(task_id,actor_id,action,reason,provider_task_id) VALUES($1,$2,$3,$4,$5)`, a.TaskID, a.ActorID, a.Action, a.Reason, a.ProviderTaskID)
	if err != nil {
		return err
	}
	return tx.Commit()
}
