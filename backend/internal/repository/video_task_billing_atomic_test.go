//go:build unit

package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func videoAtomicBillingCommand() *service.UsageBillingCommand {
	return &service.UsageBillingCommand{
		VideoTaskID: "vidtask_atomic", RequestID: "grok-video:vidtask_atomic",
		APIKeyID: 7, UserID: 8, AccountID: 9, AccountType: service.AccountTypeAPIKey,
		BalanceCost: 1.5,
		VideoUsageLog: &service.UsageLog{UserID: 8, APIKeyID: 7, AccountID: 9,
			RequestID: "grok-video:vidtask_atomic", Model: "video", VideoCount: 1,
			VideoQuality: func() *string { v := "high"; return &v }(), TotalCost: 1.5, ActualCost: 1.5},
	}
}

func expectVideoClaim(mock sqlmock.Sqlmock, cmd *service.UsageBillingCommand) {
	mock.ExpectQuery("INSERT INTO usage_billing_dedup").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectQuery("SELECT request_fingerprint.*FROM usage_billing_dedup_archive").WillReturnError(sql.ErrNoRows)
	completion := service.VideoTaskCompletion{Result: json.RawMessage(`{"url":"https://storage.invalid/video.mp4"}`), StorageKey: "video/atomic.mp4", DurationSeconds: 8, Resolution: "720p", ActualCost: 1.5}
	settlement, _ := json.Marshal(service.VideoPendingSettlement{Cost: &service.CostBreakdown{ActualCost: 1.5}, Completion: completion})
	mock.ExpectQuery("SELECT settlement,user_id,api_key_id FROM video_tasks").WithArgs(cmd.VideoTaskID).
		WillReturnRows(sqlmock.NewRows([]string{"settlement", "user_id", "api_key_id"}).AddRow(settlement, int64(8), int64(7)))
	mock.ExpectQuery("SELECT user_id,hold_amount,hold_id FROM video_tasks").WithArgs(cmd.VideoTaskID).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "hold_amount", "hold_id"}).AddRow(int64(8), 2.0, ""))
	mock.ExpectQuery(conditionalBalanceDeductSQL).WithArgs(1.5, int64(8)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(20.0))
	mock.ExpectQuery("SELECT balance::text,status FROM users").WithArgs(int64(8)).
		WillReturnRows(sqlmock.NewRows([]string{"balance", "status"}).AddRow("20.00000000", "active"))
	mock.ExpectQuery("UPDATE auto_credit_config SET debit_epoch").
		WillReturnRows(sqlmock.NewRows([]string{"debit_epoch"}))
}

func TestVideoUsageLogChargeAndCompletionCommitTogether(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	cmd := videoAtomicBillingCommand()
	cmd.Normalize()
	mock.ExpectBegin()
	expectVideoClaim(mock, cmd)
	mock.ExpectExec("INSERT INTO usage_logs").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("UPDATE usage_logs SET video_quality").WithArgs(cmd.RequestID, cmd.APIKeyID, cmd.VideoUsageLog.VideoQuality).WillReturnResult(sqlmock.NewResult(0, 1))
	completion := service.VideoTaskCompletion{Result: json.RawMessage(`{"url":"https://storage.invalid/video.mp4"}`), StorageKey: "video/atomic.mp4", DurationSeconds: 8, Resolution: "720p", ActualCost: 1.5}
	settlement, _ := json.Marshal(service.VideoPendingSettlement{Cost: &service.CostBreakdown{ActualCost: 1.5}, Completion: completion})
	mock.ExpectQuery("SELECT settlement FROM video_tasks").WithArgs(cmd.VideoTaskID).WillReturnRows(sqlmock.NewRows([]string{"settlement"}).AddRow(settlement))
	mock.ExpectExec("UPDATE video_tasks.*SET status = 'succeeded'").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	result, err := (&usageBillingRepository{db: db}).Apply(context.Background(), cmd)
	require.NoError(t, err)
	require.True(t, result.Applied)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestVideoUsageLogFailureRollsBackCharge(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	cmd := videoAtomicBillingCommand()
	cmd.Normalize()
	mock.ExpectBegin()
	expectVideoClaim(mock, cmd)
	mock.ExpectExec("INSERT INTO usage_logs").WillReturnError(errors.New("usage log unavailable"))
	mock.ExpectRollback()
	_, err = (&usageBillingRepository{db: db}).Apply(context.Background(), cmd)
	require.ErrorContains(t, err, "usage log unavailable")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestVideoDuplicateBillingRequestIsNotChargedAgain(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	cmd := videoAtomicBillingCommand()
	cmd.Normalize()
	mock.ExpectBegin()
	mock.ExpectQuery("INSERT INTO usage_billing_dedup").WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("SELECT request_fingerprint.*FROM usage_billing_dedup").WillReturnRows(sqlmock.NewRows([]string{"request_fingerprint"}).AddRow(cmd.RequestFingerprint))
	mock.ExpectRollback()
	result, err := (&usageBillingRepository{db: db}).Apply(context.Background(), cmd)
	require.NoError(t, err)
	require.False(t, result.Applied)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestVideoCreateInsufficientBalanceRollsBackReservation(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	amount := 2.0
	task := &service.VideoTask{TaskID: "vidtask_no_balance", UserID: 8, APIKeyID: 7, AccountID: 9,
		HoldAmount: &amount, BillingSnapshot: &service.VideoBillingSnapshot{ReserveBalance: true}}
	mock.ExpectBegin()
	mock.ExpectExec("SELECT pg_advisory_xact_lock_shared").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT platform,type,proxy_id,credentials FROM accounts").WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"platform", "type", "proxy_id", "credentials"}).AddRow("openai", "apikey", nil, `{}`))
	mock.ExpectExec("SELECT pg_advisory_xact_lock").WithArgs("video-user:8").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("SELECT pg_advisory_xact_lock").WithArgs("video-account:9").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(reserveBatchImageHoldSQL).WithArgs(2.0, int64(8)).WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(userExistsForBillingSQL).WithArgs(int64(8)).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(1))
	mock.ExpectRollback()
	_, err = (&videoTaskRepository{db: db, sql: db}).CreateGuarded(context.Background(), task, 0, 0)
	require.ErrorIs(t, err, service.ErrVideoInsufficientBalance)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestVideoBalanceHoldReleaseRefundsOnceWithoutBatchImageClaim(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT user_id,hold_amount,hold_id FROM video_tasks").WithArgs("vidtask_refund").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "hold_amount", "hold_id"}).AddRow(int64(8), 2.0, "vidtask_refund"))
	mock.ExpectQuery("UPDATE users SET balance=balance\\+\\$1").WithArgs(2.0, int64(8)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(10.0))
	mock.ExpectExec("UPDATE video_tasks SET hold_id=NULL").WithArgs("vidtask_refund").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	require.NoError(t, releaseVideoBalanceHold(ctx, tx, "vidtask_refund"))
	require.NoError(t, tx.Commit())

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT user_id,hold_amount,hold_id FROM video_tasks").WithArgs("vidtask_refund").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "hold_amount", "hold_id"}).AddRow(int64(8), 2.0, nil))
	mock.ExpectCommit()
	tx, err = db.BeginTx(ctx, nil)
	require.NoError(t, err)
	require.NoError(t, releaseVideoBalanceHold(ctx, tx, "vidtask_refund"))
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestVideoBalanceHoldReleaseFailureDoesNotClearMarker(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT user_id,hold_amount,hold_id FROM video_tasks").WithArgs("vidtask_refund").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "hold_amount", "hold_id"}).AddRow(int64(8), 2.0, "vidtask_refund"))
	mock.ExpectQuery("UPDATE users SET balance=balance\\+\\$1").WithArgs(2.0, int64(8)).WillReturnError(errors.New("balance write failed"))
	mock.ExpectRollback()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	require.ErrorContains(t, releaseVideoBalanceHold(ctx, tx, "vidtask_refund"), "balance write failed")
	require.NoError(t, tx.Rollback())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestVideoStaleClaimCannotSaveSettlement(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	task := &service.VideoTask{TaskID: "vidtask_stale", ClaimToken: "old-worker"}
	settlement := &service.VideoSettlement{Cost: &service.CostBreakdown{ActualCost: 1}, Completion: service.VideoTaskCompletion{ActualCost: 1}}
	mock.ExpectQuery("UPDATE video_tasks SET settlement=COALESCE").WithArgs(task.TaskID, task.ClaimToken, sqlmock.AnyArg(), "").WillReturnRows(sqlmock.NewRows([]string{"settlement"}))
	err = (&videoTaskRepository{db: db, sql: db}).SaveSettlement(context.Background(), task, settlement)
	require.ErrorIs(t, err, service.ErrVideoTaskUnavailable)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestVideoStaleClaimCannotMarkStorageFailed(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	task := &service.VideoTask{TaskID: "vidtask_stale", ClaimToken: "old-worker"}
	mock.ExpectExec("UPDATE video_tasks SET status='failed', error=").
		WithArgs(task.TaskID, task.ClaimToken, sqlmock.AnyArg(), "https://cdn.invalid/video.mp4").
		WillReturnResult(sqlmock.NewResult(0, 0))
	err = (&videoTaskRepository{db: db, sql: db}).MarkStorageFailedClaimed(context.Background(), task,
		"https://cdn.invalid/video.mp4", "storage unavailable")
	require.ErrorIs(t, err, service.ErrVideoTaskUnavailable)
	require.NoError(t, mock.ExpectationsWereMet())
}
