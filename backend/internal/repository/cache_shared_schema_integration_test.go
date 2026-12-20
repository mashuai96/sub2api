//go:build integration

package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The optional DSN is only supplied inside the network-isolated restored fixture.
// All application checks below are SELECTs or the read-only migration validator.
func TestCacheReadSharedSchemaReadiness(t *testing.T) {
	dsn := os.Getenv("SUB2API_SHARED_SCHEMA_TEST_DSN")
	if dsn == "" {
		t.Skip("isolated restored schema not configured")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var before, after int
	require.NoError(t, db.QueryRowContext(ctx, "SELECT count(*) FROM schema_migrations").Scan(&before))
	require.NoError(t, CheckMigrations(ctx, db))
	require.NoError(t, db.QueryRowContext(ctx, "SELECT count(*) FROM schema_migrations").Scan(&after))
	require.Equal(t, before, after)
	for _, query := range []string{
		"SELECT cache_read_billing, input_tokens, cache_read_tokens, account_stats_cost FROM usage_logs LIMIT 0",
		"SELECT id, user_id, api_key_id, task_id, status, group_id, platform FROM video_task_history LIMIT 0",
		"SELECT task_uuid, due_at FROM video_precharges LIMIT 0",
	} {
		rows, err := db.QueryContext(ctx, query)
		require.NoError(t, err)
		require.NoError(t, rows.Close())
	}
}
