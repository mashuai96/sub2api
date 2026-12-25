//go:build integration

package repository

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Daily-column projections of the published MS.92 SQL. Keep the old nil-start
// distinction: an increment retains existing usage, while reset leaves nil alone.
const ms92DailyIncrementSQL = `UPDATE api_keys SET
 usage_1d = CASE WHEN window_1d_start IS NOT NULL AND window_1d_start + INTERVAL '24 hours' <= NOW() THEN $1 ELSE usage_1d + $1 END,
 window_1d_start = CASE WHEN window_1d_start IS NULL OR window_1d_start + INTERVAL '24 hours' <= NOW() THEN date_trunc('day', NOW()) ELSE window_1d_start END
 WHERE id = $2 AND deleted_at IS NULL`

const ms92DailyResetSQL = `UPDATE api_keys SET
 usage_1d = CASE WHEN window_1d_start IS NOT NULL AND window_1d_start + INTERVAL '24 hours' <= NOW() THEN 0 ELSE usage_1d END,
 window_1d_start = CASE WHEN window_1d_start IS NOT NULL AND window_1d_start + INTERVAL '24 hours' <= NOW() THEN date_trunc('day', NOW()) ELSE window_1d_start END
 WHERE id = $1 AND deleted_at IS NULL`

type rollingFixedClockSQL struct {
	sqlExecutor
	now time.Time
}

func (s rollingFixedClockSQL) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	// A fixed, test-owned RFC3339 literal replaces only NOW(); production SQL
	// predicates and date_trunc anchors are executed unchanged in PostgreSQL.
	query = strings.ReplaceAll(query, "NOW()", "TIMESTAMPTZ '"+s.now.Format(time.RFC3339Nano)+"'")
	return s.sqlExecutor.ExecContext(ctx, query, args...)
}

func rollingCompatTx(t *testing.T, zone string) *sql.Tx {
	t.Helper()
	tx, err := integrationDB.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	_, err = tx.Exec("SELECT set_config('TimeZone', $1, true)", zone)
	require.NoError(t, err)
	// Temporary rows only: no user/account fixtures or durable table mutations.
	_, err = tx.Exec(`CREATE TEMP TABLE api_keys (
 id bigint PRIMARY KEY, usage_5h numeric NOT NULL DEFAULT 0,
 usage_1d numeric NOT NULL DEFAULT 8, usage_7d numeric NOT NULL DEFAULT 0,
 window_5h_start timestamptz, window_1d_start timestamptz,
 window_7d_start timestamptz, updated_at timestamptz, deleted_at timestamptz
 ) ON COMMIT DROP`)
	require.NoError(t, err)
	return tx
}

func rollingDailyState(t *testing.T, tx *sql.Tx, id int64) (float64, sql.NullTime) {
	t.Helper()
	var usage float64
	var start sql.NullTime
	require.NoError(t, tx.QueryRow("SELECT usage_1d,window_1d_start FROM api_keys WHERE id=$1", id).Scan(&usage, &start))
	return usage, start
}

func requireSameRollingState(t *testing.T, tx *sql.Tx) {
	t.Helper()
	wantUsage, wantStart := rollingDailyState(t, tx, 1)
	gotUsage, gotStart := rollingDailyState(t, tx, 2)
	require.Equal(t, wantUsage, gotUsage)
	require.Equal(t, wantStart.Valid, gotStart.Valid)
	if wantStart.Valid {
		require.True(t, wantStart.Time.Equal(gotStart.Time), "window changed across versions: want %v, got %v", wantStart.Time, gotStart.Time)
	}
}

func TestAPIKeyRollingSQLMixedWritersAndRollback(t *testing.T) {
	ctx := context.Background()
	for _, zone := range []string{"UTC", "Asia/Shanghai", "America/Los_Angeles"} {
		for _, state := range []string{"active_before_midnight", "nil_start", "expired", "future_start"} {
			for _, order := range []string{"old-new", "new-old", "new-old-new"} {
				t.Run(zone+"/"+state+"/"+order, func(t *testing.T) {
					tx := rollingCompatTx(t, zone)
					midnight := time.Date(2026, 12, 24, 16, 0, 0, 0, time.UTC)
					start := midnight.Add(-2 * time.Hour)
					var storedStart any = start
					switch state {
					case "nil_start":
						storedStart = nil
					case "expired":
						storedStart = midnight.Add(-25 * time.Hour)
					case "future_start":
						storedStart = midnight.Add(time.Hour)
					}
					_, err := tx.Exec("INSERT INTO api_keys(id,window_1d_start) VALUES(1,$1),(2,$1)", storedStart)
					require.NoError(t, err)
					writers := strings.Split(order, "-")
					for i, writer := range writers {
						clock := rollingFixedClockSQL{sqlExecutor: tx, now: midnight.Add(time.Duration(i-1) * time.Second)}
						cost := float64(i + 2)
						_, err = clock.ExecContext(ctx, ms92DailyIncrementSQL, cost, int64(1))
						require.NoError(t, err)
						if writer == "old" {
							_, err = clock.ExecContext(ctx, ms92DailyIncrementSQL, cost, int64(2))
						} else {
							err = newAPIKeyRepositoryWithSQL(nil, clock).IncrementRateLimitUsage(ctx, 2, cost)
						}
						require.NoError(t, err)
						requireSameRollingState(t, tx)
					}
				})
			}
		}
	}
}

func TestAPIKeyRollingSQLResetAndSettlementKeepMS92Anchors(t *testing.T) {
	ctx := context.Background()
	for _, zone := range []string{"UTC", "Asia/Shanghai", "America/Los_Angeles"} {
		t.Run(zone, func(t *testing.T) {
			tx := rollingCompatTx(t, zone)
			var now time.Time
			require.NoError(t, tx.QueryRow("SELECT NOW()").Scan(&now))
			for _, start := range []any{nil, now.Add(-time.Hour), now.Add(-25 * time.Hour)} {
				_, err := tx.Exec("DELETE FROM api_keys")
				require.NoError(t, err)
				_, err = tx.Exec("INSERT INTO api_keys(id,window_1d_start) VALUES(1,$1),(2,$1)", start)
				require.NoError(t, err)
				_, err = tx.Exec(ms92DailyResetSQL, int64(1))
				require.NoError(t, err)
				require.NoError(t, newAPIKeyRepositoryWithSQL(nil, tx).ResetRateLimitWindows(ctx, 2))
				requireSameRollingState(t, tx)
				if start == nil {
					usage, window := rollingDailyState(t, tx, 2)
					require.Equal(t, 8.0, usage)
					require.False(t, window.Valid)
				}
				// The transactional settlement writer must share the very same
				// rules with both the repo writer and a rollback to MS.92.
				for _, candidate := range []bool{true, false, true} {
					_, err = tx.Exec(ms92DailyIncrementSQL, 2.0, int64(1))
					require.NoError(t, err)
					if candidate {
						err = incrementUsageBillingAPIKeyRateLimit(ctx, tx, 2, 2)
					} else {
						_, err = tx.Exec(ms92DailyIncrementSQL, 2.0, int64(2))
					}
					require.NoError(t, err)
					requireSameRollingState(t, tx)
				}
			}
		})
	}
}
