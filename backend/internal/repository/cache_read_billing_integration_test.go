//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestCacheReadBillingFrozenAuditSurvivesReplay(t *testing.T) {
	ctx := context.Background()
	repo, cmd, usage, _ := durableBillingFixture(t)
	usage.CacheReadTokens, usage.InputTokens = 6500, 3500
	cmd.CacheReadTokens, cmd.InputTokens = 6500, 3500
	originalRate := .15
	usage.RateMultiplier = .04
	usage.DiscountOriginalRate = &originalRate
	usage.CacheReadBilling = &service.CacheReadBillingAudit{Version: 1, EventID: cmd.RequestID, Sample: .25, SelectedValue: 15,
		Policy:        service.CacheReadPolicy{Enabled: true, Mode: "subtract", SubtractMin: 15, SubtractMax: 15},
		OriginalUsage: json.RawMessage(`{"input_tokens":2000,"cache_read_input_tokens":8000}`),
		Original:      service.CacheReadTokenBuckets{Input: 2000, CacheRead: 8000}, Billed: service.CacheReadTokenBuckets{Input: 3500, CacheRead: 6500}}
	wantAudit, err := json.Marshal(usage.CacheReadBilling)
	require.NoError(t, err)
	assertAudit := func(audit *service.CacheReadBillingAudit) {
		t.Helper()
		got, err := json.Marshal(audit)
		require.NoError(t, err)
		require.JSONEq(t, string(wantAudit), string(got))
	}
	require.NoError(t, repo.StageUsageBilling(ctx, &cmd, &usage))
	// Recovery must use the durable envelope, never today's account configuration.
	_, err = repo.db.ExecContext(ctx, `UPDATE accounts SET extra='{"cache_read_policy_enabled":false}' WHERE id=$1`, cmd.AccountID)
	require.NoError(t, err)
	key := service.UsageBillingEventKey{RequestID: cmd.RequestID, APIKeyID: cmd.APIKeyID}
	for i := 0; i < 2; i++ {
		r, err := repo.ApplyStagedUsageBilling(ctx, key)
		require.NoError(t, err)
		require.Equal(t, i == 0, r.Result.Applied)
		assertAudit(r.Event.Usage.CacheReadBilling)
		require.Equal(t, &originalRate, r.Event.Usage.DiscountOriginalRate)
	}
	var id int64
	var balance float64
	require.NoError(t, repo.db.QueryRowContext(ctx, `SELECT id FROM usage_logs WHERE request_id=$1 AND api_key_id=$2`, cmd.RequestID, cmd.APIKeyID).Scan(&id))
	log, err := (&usageLogRepository{sql: repo.db}).GetByID(ctx, id)
	require.NoError(t, err)
	assertAudit(log.CacheReadBilling)
	require.Equal(t, &originalRate, log.DiscountOriginalRate)
	require.Equal(t, .04, log.RateMultiplier)
	require.Equal(t, 6500, log.CacheReadTokens)
	FlushBillingKeyQuota(t, repo.db)
	var quotaUsed float64
	require.NoError(t, repo.db.QueryRowContext(ctx, `SELECT quota_used FROM api_keys WHERE id=$1`, cmd.APIKeyID).Scan(&quotaUsed))
	require.Equal(t, 1.0, quotaUsed)
	require.NoError(t, repo.db.QueryRowContext(ctx, `SELECT balance FROM users WHERE id=$1`, cmd.UserID).Scan(&balance))
	require.Equal(t, 99.0, balance)
}
