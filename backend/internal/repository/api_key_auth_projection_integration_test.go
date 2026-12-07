//go:build integration

package repository

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"sync/atomic"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func authProjectionFixture(t *testing.T, client *dbent.Client) (*service.APIKey, *service.Group) {
	t.Helper()
	ctx := context.Background()
	suffix := time.Now().UnixNano()
	g := mustCreateGroup(t, client, &service.Group{
		Name: fmt.Sprintf("auth-projection-%d", suffix), Platform: service.PlatformOpenAI,
		RateMultiplier: 0.37, ProfitControlEnabled: true, ProfitMinMargin: 0.2, ProfitSafetyBuffer: 0.03,
		ForceOpenAIFast: true, FreeOpenAIFast: true, ForceOpenAIUltrafast: true, FreeOpenAIUltrafast: true,
		ModelAllowlist: service.GroupModelAllowlist{Enabled: true, Models: []string{"gpt-fixture"}},
	})
	extra := mustCreateGroup(t, client, &service.Group{Name: fmt.Sprintf("auth-extra-%d", suffix), RateMultiplier: 1})
	u := mustCreateUser(t, client, &service.User{Email: fmt.Sprintf("auth-%d@example.test", suffix),
		Balance: 123.45, AllowedGroups: []int64{extra.ID, g.ID}})
	expires := time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond)
	k := &service.APIKey{Key: fmt.Sprintf("sk-synthetic-auth-%d", suffix), UserID: u.ID, GroupID: &g.ID,
		GroupIDs: []int64{g.ID, extra.ID}, Name: "synthetic-auth", Status: service.StatusActive,
		Quota: 100, QuotaUsed: 2, ConcurrencyLimit: 3, RateLimit5h: 5, RateLimit1d: 10, RateLimit7d: 20,
		ExpiresAt: &expires, IPWhitelist: []string{"192.0.2.0/24"}, IPBlacklist: []string{"192.0.2.5"}}
	r := newAPIKeyRepositoryWithSQL(client, client)
	require.NoError(t, r.Create(ctx, k))
	_, err := client.ExecContext(ctx, `INSERT INTO user_group_rate_multipliers(user_id,group_id,denied_models,rpm_override)
	 VALUES($1,$2,'["private-model"]',0)`, u.ID, g.ID)
	require.NoError(t, err)
	_, err = client.ExecContext(ctx, `UPDATE api_keys SET model_mapping='{"gpt-fixture":"upstream-fixture"}',
	 reasoning_effort='high',allow_long_context=false,context_token_limit=12345 WHERE id=$1`, k.ID)
	require.NoError(t, err)
	return k, extra
}

func assertAuthProjectionParity(t *testing.T, ctx context.Context, r *apiKeyRepository, key string) *service.APIKey {
	t.Helper()
	old, oldErr := r.getByKeyForAuthLegacy(ctx, key)
	projected, err := r.GetByKeyForAuthProjection(ctx, key)
	if oldErr != nil {
		require.ErrorIs(t, err, service.ErrAPIKeyNotFound)
		require.Nil(t, projected)
		return nil
	}
	require.NoError(t, err)
	require.True(t, projected.GroupPolicyRead)
	got := projected.Key
	if old.User != nil {
		if old.GroupID != nil && *old.GroupID > 0 {
			policy := &userGroupRateRepository{sql: r.sql}
			old.User.UserGroupDeniedModels, err = policy.GetDeniedModelsByUserAndGroup(ctx, old.UserID, *old.GroupID)
			require.NoError(t, err)
			old.User.UserGroupRPMOverride, err = policy.GetRPMOverrideByUserAndGroup(ctx, old.UserID, *old.GroupID)
			require.NoError(t, err)
			old.User.UserGroupRPMOverrideGroupID = *old.GroupID
		}
		sort.Slice(old.User.AllowedGroups, func(i, j int) bool { return old.User.AllowedGroups[i] < old.User.AllowedGroups[j] })
	}
	require.Equal(t, old, got, "all authorization, price and limit fields must match")
	return got
}

func TestAuthProjectionPostgresParity(t *testing.T) {
	ctx := context.Background()
	tx, err := integrationEntClient.Tx(ctx)
	require.NoError(t, err)
	defer tx.Rollback()
	client := tx.Client()
	r := newAPIKeyRepositoryWithSQL(client, client)
	k, extra := authProjectionFixture(t, client)
	got := assertAuthProjectionParity(t, ctx, r, k.Key)
	require.Equal(t, 12345, got.ContextTokenLimit)
	require.Equal(t, 0, *got.User.UserGroupRPMOverride)
	require.True(t, got.Group.FreeOpenAIUltrafast)
	require.Equal(t, 0.03, got.Group.ProfitSafetyBuffer)
	for _, step := range []struct {
		name, query string
		id          int64
	}{
		{"disabled_key", `UPDATE api_keys SET status='disabled' WHERE id=$1`, k.ID},
		{"expired_quota", `UPDATE api_keys SET status='active',expires_at=now()-interval '1 day',quota_used=quota WHERE id=$1`, k.ID},
		{"disabled_user", `UPDATE users SET status='disabled',restrict_public_groups=true,rpm_limit=17 WHERE id=$1`, k.UserID},
		{"disabled_group", `UPDATE groups SET status='disabled',model_allowlist='{"enabled":true,"models":["other"]}' WHERE id=$1`, *k.GroupID},
		{"changed_policy", `UPDATE user_group_rate_multipliers SET denied_models='["changed-model"]',rpm_override=27 WHERE user_id=$1`, k.UserID},
		{"nil_rpm", `UPDATE user_group_rate_multipliers SET rpm_override=NULL WHERE user_id=$1`, k.UserID},
		{"deleted_extra_group", `UPDATE groups SET deleted_at=now() WHERE id=$1`, extra.ID},
		{"removed_extra_binding", `DELETE FROM api_key_groups WHERE api_key_id=$1`, k.ID},
		{"deleted_primary_group", `UPDATE groups SET deleted_at=now() WHERE id=$1`, *k.GroupID},
		{"no_primary_group", `UPDATE api_keys SET group_id=NULL WHERE id=$1`, k.ID},
		{"deleted_owner", `UPDATE users SET deleted_at=now() WHERE id=$1`, k.UserID},
		{"deleted_key", `UPDATE api_keys SET deleted_at=now() WHERE id=$1`, k.ID},
	} {
		t.Run(step.name, func(t *testing.T) {
			_, err := client.ExecContext(ctx, step.query, step.id)
			require.NoError(t, err)
			assertAuthProjectionParity(t, ctx, r, k.Key)
		})
	}
}

func TestAuthProjectionPostgresTransactionVisibility(t *testing.T) {
	ctx := context.Background()
	tx, err := integrationEntClient.Tx(ctx)
	require.NoError(t, err)
	defer tx.Rollback()
	k, _ := authProjectionFixture(t, tx.Client())
	r := newAPIKeyRepositoryWithSQL(integrationEntClient, integrationDB)
	_, err = r.GetByKeyForAuthProjection(ctx, k.Key)
	require.ErrorIs(t, err, service.ErrAPIKeyNotFound)
	txCtx := dbent.NewTxContext(ctx, tx)
	projected, err := r.GetByKeyForAuthProjection(txCtx, k.Key)
	require.NoError(t, err)
	require.Equal(t, k.ID, projected.Key.ID)
	_, err = tx.Client().ExecContext(ctx, `UPDATE api_keys SET status='disabled' WHERE id=$1`, k.ID)
	require.NoError(t, err)
	projected, err = r.GetByKeyForAuthProjection(txCtx, k.Key)
	require.NoError(t, err)
	require.Equal(t, "disabled", projected.Key.Status)
	cancelled, cancel := context.WithCancel(txCtx)
	cancel()
	_, err = r.GetByKeyForAuthProjection(cancelled, k.Key)
	require.Error(t, err)
}

type authLatencyDriver struct {
	*entsql.Driver
	delay time.Duration
	calls atomic.Int64
}

func (d *authLatencyDriver) Query(ctx context.Context, query string, args, result any) error {
	d.calls.Add(1)
	timer := time.NewTimer(d.delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	}
	return d.Driver.Query(ctx, query, args, result)
}

func (d *authLatencyDriver) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	d.calls.Add(1)
	timer := time.NewTimer(d.delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
	}
	return d.Driver.QueryContext(ctx, query, args...)
}

func TestAuthProjectionPostgresRTTComparison(t *testing.T) {
	ctx := context.Background()
	tx, err := integrationEntClient.Tx(ctx)
	require.NoError(t, err)
	k, _ := authProjectionFixture(t, tx.Client())
	require.NoError(t, tx.Commit())
	// All records are synthetic and live only in the disposable fixture database.
	for _, rtt := range []time.Duration{0, 20 * time.Millisecond, 40 * time.Millisecond} {
		t.Run(rtt.String(), func(t *testing.T) {
			driver := &authLatencyDriver{Driver: entsql.OpenDB(dialect.Postgres, integrationDB), delay: rtt}
			raw := &delayedAdmissionSQL{sqlExecutor: integrationDB, delay: rtt}
			r := newAPIKeyRepositoryWithSQL(dbent.NewClient(dbent.Driver(driver)), raw)
			policy := &userGroupRateRepository{sql: raw}
			for _, projected := range []bool{false, true} {
				driver.calls.Store(0)
				raw.calls.Store(0)
				var samples []time.Duration
				for range 10 {
					start := time.Now()
					if projected {
						_, err = r.GetByKeyForAuthProjection(ctx, k.Key)
					} else {
						_, err = r.getByKeyForAuthLegacy(ctx, k.Key)
						require.NoError(t, err)
						_, err = policy.GetDeniedModelsByUserAndGroup(ctx, k.UserID, *k.GroupID)
						require.NoError(t, err)
						_, err = policy.GetRPMOverrideByUserAndGroup(ctx, k.UserID, *k.GroupID)
					}
					require.NoError(t, err)
					samples = append(samples, time.Since(start))
				}
				sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
				calls := driver.calls.Load() + raw.calls.Load()
				if projected {
					require.EqualValues(t, 10, calls)
				} else {
					require.GreaterOrEqual(t, calls, int64(70))
				}
				t.Logf("auth injected RTT=%s projected=%t query_count=%d median=%s p95=%s samples=10", rtt, projected, calls/10, samples[5], samples[9])
			}
		})
	}
}
