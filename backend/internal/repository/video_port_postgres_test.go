//go:build video_integration

package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// This suite must use a disposable, empty database, never a production DSN.
func TestVideoPortPostgres(t *testing.T) {
	dsn := os.Getenv("VIDEO_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("VIDEO_TEST_POSTGRES_DSN must name an isolated test database")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	var database string
	require.NoError(t, db.QueryRow("SELECT current_database()").Scan(&database))
	require.True(t, database == "sub_ms_video_test" || strings.HasPrefix(database, "sub_ms_video_test_"))
	require.NoError(t, ApplyMigrations(ctx, db))
	require.NoError(t, ApplyMigrations(ctx, db))
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	groups := NewGroupRepository(client, db)
	groupPrice := 1.25
	group := &service.Group{Name: "video persistence", Platform: service.PlatformOpenAI, Status: service.StatusActive,
		SubscriptionType: service.SubscriptionTypeStandard, RateMultiplier: 1, VideoPricingMode: "per_request",
		VideoMaxInflightPerUser: 0, VideoPerRequestPrice720P: &groupPrice,
		VideoPriceRules: []service.VideoPriceRule{{Model: "video", Quality: "high", Mode: service.VideoPricingPerSecond, UnitPrice: 0.25}}}
	require.NoError(t, groups.Create(ctx, group))
	fetched, err := groups.GetByID(ctx, group.ID)
	require.NoError(t, err)
	require.Equal(t, group.VideoPriceRules, fetched.VideoPriceRules)
	require.Zero(t, fetched.VideoMaxInflightPerUser)
	require.Equal(t, groupPrice, *fetched.VideoPerRequestPrice720P)
	fetched.VideoPriceRules = []service.VideoPriceRule{}
	fetched.VideoPerRequestPrice720P = nil
	fetched.VideoMaxInflightPerUser = 7
	require.NoError(t, groups.Update(ctx, fetched))
	pricing, err := NewVideoGroupPricingRepository(db).GetVideoGroupPricing(ctx, group.ID)
	require.NoError(t, err)
	require.Equal(t, service.VideoPricingPerRequest, pricing.Mode)
	require.Nil(t, pricing.PerRequestPrice720P)
	require.Empty(t, pricing.Rules)
	require.Equal(t, 7, pricing.MaxInflightPerUser)
	var user, key, account int64
	require.NoError(t, db.QueryRow(`INSERT INTO users(email,password_hash,role,balance,status) VALUES('video@example.invalid','synthetic','user',100,'active') RETURNING id`).Scan(&user))
	require.NoError(t, db.QueryRow(`INSERT INTO accounts(name,platform,type,credentials,status) VALUES('video fixture','openai','apikey','{}','active') RETURNING id`).Scan(&account))
	require.NoError(t, db.QueryRow(`INSERT INTO api_keys(user_id,key,name,status) VALUES($1,'sk-synthetic-video','video fixture','active') RETURNING id`, user).Scan(&key))
	repo := &videoTaskRepository{db: db, sql: db}
	amount := 2.0
	task := &service.VideoTask{TaskID: "vidtask_integration", UserID: user, APIKeyID: key, AccountID: account,
		Protocol: service.VideoProtocolOpenAIVideo, Model: "video", Status: service.VideoTaskQueued,
		RequestPayload: json.RawMessage(`{"model":"video","prompt":"test"}`), PricingMode: service.VideoPricingPerSecond,
		HoldAmount: &amount, Currency: "USD", ExpiresAt: time.Now().Add(time.Hour),
		BillingSnapshot: &service.VideoBillingSnapshot{ReserveBalance: true, RateMultiplier: 1, AccountRateMultiplier: 1}}
	_, err = repo.CreateGuarded(ctx, task, 1, 1)
	require.NoError(t, err)
	var balance, frozen float64
	require.NoError(t, db.QueryRow(`SELECT balance,frozen_balance FROM users WHERE id=$1`, user).Scan(&balance, &frozen))
	require.Equal(t, 98.0, balance)
	require.Equal(t, 2.0, frozen)
	second := *task
	second.TaskID = "vidtask_over_limit"
	_, err = repo.CreateGuarded(ctx, &second, 1, 1)
	require.ErrorIs(t, err, service.ErrVideoTaskTooManyInflight)
	require.NoError(t, repo.MarkSubmitted(ctx, task.TaskID, "upstream-test", "video", json.RawMessage(`{}`)))
	require.NoError(t, repo.MarkSubmitted(ctx, task.TaskID, "upstream-test", "video", json.RawMessage(`{}`)))
	require.ErrorIs(t, repo.MarkSubmitted(ctx, task.TaskID, "other-upstream", "video", nil), service.ErrVideoTaskUnavailable)
	task.ClaimToken = "test-worker"
	claimed, err := repo.ClaimProcessing(ctx, task.TaskID, task.ClaimToken)
	require.NoError(t, err)
	require.True(t, claimed)
	completion := service.VideoTaskCompletion{ActualCost: 1.5, DurationSeconds: 8, Resolution: "720p", StorageKey: "video/test.mp4", Result: json.RawMessage(`{"url":"https://storage.invalid/test.mp4"}`)}
	require.NoError(t, repo.SaveSettlement(ctx, task, &service.VideoSettlement{Task: task, Cost: &service.CostBreakdown{TotalCost: 1.5, ActualCost: 1.5}, Completion: completion}))
	billing := &usageBillingRepository{db: db}
	quality := "high"
	makeCmd := func() *service.UsageBillingCommand {
		return &service.UsageBillingCommand{VideoTaskID: task.TaskID, RequestID: task.TaskID, APIKeyID: key, UserID: user, AccountID: account,
			AccountType: service.AccountTypeAPIKey, BalanceCost: 1.5, VideoUsageLog: &service.UsageLog{UserID: user, APIKeyID: key, AccountID: account, RequestID: task.TaskID,
				Model: "video", VideoCount: 1, VideoQuality: &quality, TotalCost: 1.5, ActualCost: 1.5, CreatedAt: time.Now()}}
	}
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := billing.Apply(ctx, makeCmd()); errs <- e }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		require.NoError(t, e)
	}
	require.NoError(t, db.QueryRow(`SELECT balance,frozen_balance FROM users WHERE id=$1`, user).Scan(&balance, &frozen))
	require.Equal(t, 98.5, balance)
	require.Zero(t, frozen)
	stored, err := repo.GetByTaskID(ctx, task.TaskID)
	require.NoError(t, err)
	require.Equal(t, service.VideoTaskSucceeded, stored.Status)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM usage_logs WHERE request_id=$1 AND video_quality='high'`, task.TaskID).Scan(&count))
	require.Equal(t, 1, count)
	logs := []service.UsageLog{
		{RequestID: task.TaskID, UserID: user, APIKeyID: key, VideoCount: 1},
		{RequestID: task.TaskID, UserID: user + 1, APIKeyID: key, VideoCount: 1},
		{RequestID: task.TaskID, UserID: user, APIKeyID: key + 1, VideoCount: 1},
	}
	usage := &usageLogRepository{sql: db}
	require.NoError(t, usage.loadVideoStorageKeys(ctx, logs))
	require.Equal(t, "video/test.mp4", *logs[0].VideoStorageKey)
	require.Nil(t, logs[1].VideoStorageKey)
	require.Nil(t, logs[2].VideoStorageKey)
	require.NoError(t, repo.MarkStorageDeleted(ctx, task.TaskID))
	logs[0].VideoStorageKey = nil
	require.NoError(t, usage.loadVideoStorageKeys(ctx, logs))
	require.Nil(t, logs[0].VideoStorageKey)
	second.TaskID = "vidtask_refund"
	second.HoldID = nil
	_, err = repo.CreateGuarded(ctx, &second, 1, 1)
	require.NoError(t, err)
	require.NoError(t, repo.Fail(ctx, second.TaskID, "synthetic", "failed", 502))
	require.NoError(t, repo.Fail(ctx, second.TaskID, "synthetic", "failed", 502))
	require.ErrorIs(t, repo.MarkSubmitted(ctx, second.TaskID, "late-submit", "video", nil), service.ErrVideoTaskUnavailable)
	require.NoError(t, db.QueryRow(`SELECT balance,frozen_balance FROM users WHERE id=$1`, user).Scan(&balance, &frozen))
	require.Equal(t, 98.5, balance)
	require.Zero(t, frozen)

	t.Run("work queues guards and reconciliation", func(t *testing.T) {
		third := *task
		third.TaskID = "vidtask_queue"
		third.HoldID = nil
		third.PendingSettlement = nil
		third.ClaimToken = ""
		third.ProviderTaskID = ""
		third.Status = service.VideoTaskQueued
		third.ExpectedAccountFingerprint, err = service.VideoAccountFingerprint(&service.Account{Platform: "openai", Type: "apikey", Credentials: map[string]any{}})
		require.NoError(t, err)
		_, err = db.Exec(`UPDATE accounts SET updated_at=NOW()+INTERVAL '1 second',last_used_at=NOW() WHERE id=$1`, account)
		require.NoError(t, err)
		_, err := repo.CreateGuarded(ctx, &third, 10, 10)
		require.NoError(t, err)
		_, err = db.Exec(`UPDATE accounts SET credentials='{"base_url":"https://changed.invalid"}' WHERE id=$1`, account)
		require.ErrorContains(t, err, "VIDEO_ACCOUNT_IN_USE")
		_, err = db.Exec(`UPDATE accounts SET priority=1100 WHERE id=$1`, account)
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO settings(key,value) VALUES('image_storage_config','{}') ON CONFLICT(key) DO UPDATE SET value='{}'`)
		require.ErrorContains(t, err, "VIDEO_STORAGE_IN_USE")
		require.NoError(t, repo.MarkSubmissionUncertain(ctx, third.TaskID))
		_, err = db.Exec(`UPDATE video_tasks SET expires_at=NOW()-INTERVAL '1 hour' WHERE task_id=$1`, third.TaskID)
		require.NoError(t, err)
		require.NoError(t, repo.MarkExpired(ctx, third.TaskID))
		unknown, err := repo.GetByTaskID(ctx, third.TaskID)
		require.NoError(t, err)
		require.Equal(t, service.VideoWorkReview, unknown.WorkPhase)
		require.NotNil(t, unknown.HoldID)
		require.NoError(t, repo.ApplyAction(ctx, service.VideoTaskAction{TaskID: third.TaskID, ActorID: user, Action: "attach_provider_task", Reason: "synthetic verified exact request", ProviderTaskID: "recovered-provider-task"}))
		work, err := repo.ListWork(ctx, service.VideoWorkPoll, 10)
		require.NoError(t, err)
		require.Len(t, work, 1)
		current := work[0]
		current.ClaimToken = "queue-test"
		claimed, err := repo.ClaimProcessing(ctx, current.TaskID, current.ClaimToken)
		require.NoError(t, err)
		require.True(t, claimed)
		require.NoError(t, repo.FinishWorkAttempt(ctx, current, fmt.Errorf("secret=https://hidden.invalid")))
		require.NoError(t, repo.ReleaseProcessing(ctx, current.TaskID, current.ClaimToken))
		current, err = repo.GetByTaskID(ctx, current.TaskID)
		require.NoError(t, err)
		require.Equal(t, 1, current.RetryCount)
		require.Equal(t, "VIDEO_POLL_RETRY", current.WorkError)
		require.True(t, current.NextAttemptAt.After(time.Now()))
		claimed, err = repo.ClaimProcessing(ctx, current.TaskID, "too-soon")
		require.NoError(t, err)
		require.False(t, claimed)
		_, err = db.Exec(`UPDATE video_tasks SET next_attempt_at=NOW() WHERE task_id=$1`, current.TaskID)
		require.NoError(t, err)
		current.ClaimToken = "storage-test"
		claimed, err = repo.ClaimProcessing(ctx, current.TaskID, current.ClaimToken)
		require.NoError(t, err)
		require.True(t, claimed)
		require.NoError(t, repo.SaveOutputMetadata(ctx, current, &service.VideoResult{UpstreamURL: "https://cdn.invalid/file", DurationSec: 6, Resolution: "720p"}))
		require.NoError(t, repo.ReleaseProcessing(ctx, current.TaskID, current.ClaimToken))
		work, err = repo.ListWork(ctx, service.VideoWorkStorage, 10)
		require.NoError(t, err)
		require.Len(t, work, 1)
		current = work[0]
		current.ClaimToken = "backoff-test"
		current.RetryCount = 7
		claimed, err = repo.ClaimProcessing(ctx, current.TaskID, current.ClaimToken)
		require.NoError(t, err)
		require.True(t, claimed)
		require.NoError(t, repo.FinishWorkAttempt(ctx, current, fmt.Errorf("storage unavailable")))
		require.NoError(t, repo.ReleaseProcessing(ctx, current.TaskID, current.ClaimToken))
		current, err = repo.GetByTaskID(ctx, current.TaskID)
		require.NoError(t, err)
		require.Equal(t, service.VideoWorkReview, current.WorkPhase)
		require.NoError(t, repo.ApplyAction(ctx, service.VideoTaskAction{TaskID: current.TaskID, ActorID: user, Action: "resolve_without_charge", Reason: "synthetic operator absorbs cost"}))
		actions, err := repo.ListActions(ctx, current.TaskID)
		require.NoError(t, err)
		require.Len(t, actions, 2)
		_, err = db.Exec(`UPDATE accounts SET credentials='{"base_url":"https://changed.invalid"}' WHERE id=$1`, account)
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO settings(key,value) VALUES('image_storage_config','{}') ON CONFLICT(key) DO UPDATE SET value='{}'`)
		require.NoError(t, err)
		require.NoError(t, db.QueryRow(`SELECT balance,frozen_balance FROM users WHERE id=$1`, user).Scan(&balance, &frozen))
		require.Equal(t, 98.5, balance)
		require.Zero(t, frozen)
	})
}
