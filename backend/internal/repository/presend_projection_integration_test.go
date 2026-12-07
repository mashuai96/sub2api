//go:build integration

package repository

import (
	"context"
	"database/sql"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestPresendProjectionIntegrationCommittedMutations(t *testing.T) {
	ctx := context.Background()
	a, err := integrationEntClient.Account.Create().SetName("projection-only-synthetic").SetPlatform("openai").SetType("apikey").SetCredentials(map[string]any{"api_key": "synthetic"}).SetStatus("active").SetSchedulable(true).Save(ctx)
	require.NoError(t, err)
	g := createEntGroup(t, ctx, integrationEntClient, "projection-only-group")
	_, err = integrationEntClient.AccountGroup.Create().SetAccountID(a.ID).SetGroupID(g.ID).SetAllowedModels([]string{"gpt-test"}).Save(ctx)
	require.NoError(t, err)
	r := &accountRepository{client: integrationEntClient, sql: integrationDB}
	first, err := r.GetOpenAITurnAdmissionSnapshot(ctx, a.ID)
	require.NoError(t, err)
	require.True(t, first.IndependentControlsRead)
	require.False(t, *first.AuthConnectionsManaged)
	require.True(t, first.Account.IsModelAllowedInGroup(&g.ID, "gpt-test"))
	for _, change := range []struct {
		name, sql string
		check     func(*service.OpenAITurnAdmissionSnapshot)
	}{
		{"performance_pause", `INSERT INTO account_performance_monitors(account_id,paused) VALUES($1,true)`, func(s *service.OpenAITurnAdmissionSnapshot) { require.True(t, s.Account.PerformancePaused) }},
		{"performance_resume", `UPDATE account_performance_monitors SET paused=false WHERE account_id=$1`, func(s *service.OpenAITurnAdmissionSnapshot) { require.False(t, s.Account.PerformancePaused) }},
		{"ai_pause", `INSERT INTO ai_ops_controls(account_id,ai_paused) VALUES($1,true)`, func(s *service.OpenAITurnAdmissionSnapshot) { require.True(t, s.Account.PerformancePaused) }},
		{"ai_resume", `UPDATE ai_ops_controls SET ai_paused=false WHERE account_id=$1`, func(s *service.OpenAITurnAdmissionSnapshot) { require.False(t, s.Account.PerformancePaused) }},
		{"managed_policy", `INSERT INTO openai_auth_connection_policies(account_id,enabled) VALUES($1,true)`, func(s *service.OpenAITurnAdmissionSnapshot) { require.True(t, *s.AuthConnectionsManaged) }},
		{"policy_revoked", `UPDATE openai_auth_connection_policies SET enabled=false WHERE account_id=$1`, func(s *service.OpenAITurnAdmissionSnapshot) { require.False(t, *s.AuthConnectionsManaged) }},
		{"disable", `UPDATE accounts SET status='disabled' WHERE id=$1`, func(s *service.OpenAITurnAdmissionSnapshot) { require.False(t, s.Account.IsSchedulable()) }},
		{"credential_rotation", `UPDATE accounts SET status='active',credentials='{"api_key":"rotated"}'::jsonb WHERE id=$1`, func(s *service.OpenAITurnAdmissionSnapshot) {
			require.Equal(t, "rotated", s.Account.Credentials["api_key"])
		}},
		{"model_restriction", `UPDATE account_groups SET allowed_models='["other"]'::jsonb WHERE account_id=$1`, func(s *service.OpenAITurnAdmissionSnapshot) {
			require.False(t, s.Account.IsModelAllowedInGroup(&g.ID, "gpt-test"))
		}},
		{"group_removal", `DELETE FROM account_groups WHERE account_id=$1`, func(s *service.OpenAITurnAdmissionSnapshot) { require.Empty(t, s.Account.GroupIDs) }},
	} {
		t.Run(change.name, func(t *testing.T) {
			_, err := integrationDB.ExecContext(ctx, change.sql, a.ID)
			require.NoError(t, err)
			s, err := r.GetOpenAITurnAdmissionSnapshot(ctx, a.ID)
			require.NoError(t, err)
			change.check(s)
		})
	}
	_, err = integrationDB.ExecContext(ctx, `UPDATE accounts SET deleted_at=now() WHERE id=$1`, a.ID)
	require.NoError(t, err)
	_, err = r.GetOpenAITurnAdmissionSnapshot(ctx, a.ID)
	require.ErrorIs(t, err, service.ErrAccountNotFound)
}

type delayedAdmissionSQL struct {
	sqlExecutor
	delay time.Duration
	calls atomic.Int64
}

func (d *delayedAdmissionSQL) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	d.calls.Add(1)
	timer := time.NewTimer(d.delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
	}
	return d.sqlExecutor.QueryContext(ctx, q, args...)
}

func TestPresendProjectionIntegrationRTTBudget(t *testing.T) {
	ctx := context.Background()
	a, err := integrationEntClient.Account.Create().SetName("rtt-only-synthetic").SetPlatform("openai").SetType("apikey").SetCredentials(map[string]any{"api_key": "synthetic"}).SetStatus("active").SetSchedulable(true).Save(ctx)
	require.NoError(t, err)
	defer integrationEntClient.Account.DeleteOneID(a.ID).Exec(ctx)
	for _, rtt := range []time.Duration{20 * time.Millisecond, 40 * time.Millisecond} {
		t.Run(rtt.String(), func(t *testing.T) {
			d := &delayedAdmissionSQL{sqlExecutor: integrationDB, delay: rtt}
			r := &accountRepository{client: integrationEntClient, sql: d}
			start := time.Now()
			for range 10 {
				_, err := r.GetOpenAITurnAdmissionSnapshot(ctx, a.ID)
				require.NoError(t, err)
			}
			elapsed := time.Since(start) / 10
			require.EqualValues(t, 10, d.calls.Load())
			t.Logf("single-statement actual PostgreSQL projection injected RTT=%s average=%s query_count=1", rtt, elapsed)
			require.Less(t, elapsed, 300*time.Millisecond, fmt.Sprint("unexpected local processing overhead"))
		})
	}
}
