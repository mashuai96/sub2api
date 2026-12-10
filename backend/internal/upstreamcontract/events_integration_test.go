package upstreamcontract

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

type sqlSettings struct{ db *sql.DB }

func (s sqlSettings) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	values := map[string]string{}
	for _, key := range keys {
		var value string
		err := s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=$1", key).Scan(&value)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		values[key] = value
	}
	return values, nil
}
func (s sqlSettings) Set(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES($1,$2) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value)
	return err
}

// Run only against the task-owned network-isolated PostgreSQL container.
func TestContractPostgresSettingsEventsAndMigration(t *testing.T) {
	dsn := os.Getenv("UPSTREAM_CONTRACT_TEST_DSN")
	if dsn == "" {
		t.Skip("isolated PostgreSQL fixture not configured")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(4)
	ctx := context.Background()
	_, err = db.ExecContext(ctx, `CREATE TABLE groups(id BIGINT PRIMARY KEY,name TEXT NOT NULL); INSERT INTO groups VALUES(7,'CCmax fixture'),(8,'Other fixture'); CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT NOT NULL);`)
	require.NoError(t, err)
	migration, err := os.ReadFile(os.Getenv("UPSTREAM_CONTRACT_TEST_MIGRATION"))
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(migration))
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(migration))
	require.NoError(t, err)
	m := New(sqlSettings{db}, db)
	policy := Settings{Enabled: true, Scope: "selected", GroupIDs: []int64{7}, Guidance: true, Monitor: true}
	_, err = m.Save(ctx, policy)
	require.NoError(t, err)
	peer := New(sqlSettings{db}, db)
	saved, err := peer.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, policy, saved)
	e := Event{RequestID: "fixture-rejected", GroupID: 7, AccountID: 42, Model: "fixture-model", Protocol: "responses", Kind: "rejection", Reason: "content_blocked", HTTPStatus: 200, Streaming: true}
	m.Record(e)
	m.Record(e)
	e.RequestID = "fixture-refused"
	e.Kind = "refusal"
	e.Reason = "content_filter"
	m.Record(e)
	e.RequestID = "fixture-probe"
	e.GroupID = 8
	e.Kind = "probe"
	e.Reason = "probe_guard"
	m.Record(e)
	require.Eventually(t, func() bool {
		var n int
		_ = db.QueryRow("SELECT count(*) FROM upstream_response_events").Scan(&n)
		return n == 3 && len(m.active) == 0
	}, 4*time.Second, 10*time.Millisecond)
	f := Filter{Start: time.Now().Add(-time.Hour), End: time.Now().Add(time.Second), Page: 1, PageSize: 1}
	all, err := m.List(ctx, f)
	require.NoError(t, err)
	require.EqualValues(t, 3, all.Total)
	require.Len(t, all.Items, 1)
	require.Len(t, all.Summary, 3)
	require.EqualValues(t, 0, all.Health.WriteFailures)
	f.GroupID = 7
	f.PageSize = 20
	filtered, err := m.List(ctx, f)
	require.NoError(t, err)
	require.EqualValues(t, 2, filtered.Total)
	for _, e := range filtered.Items {
		require.EqualValues(t, 7, e.GroupID)
		require.Equal(t, "CCmax fixture", e.GroupName)
	}
	f.Kind = "probe"
	empty, err := m.List(ctx, f)
	require.NoError(t, err)
	require.Zero(t, empty.Total)
	require.Empty(t, empty.Items)
	_, err = db.Exec(`DELETE FROM groups WHERE id=7`)
	require.NoError(t, err)
	f.Kind = ""
	history, err := m.List(ctx, f)
	require.NoError(t, err)
	require.EqualValues(t, 2, history.Total)
	require.Empty(t, history.Items[0].GroupName)
	f.Kind = "probe'; DROP TABLE groups; --"
	_, err = m.List(ctx, f)
	require.Error(t, err)
	var n int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM groups").Scan(&n))
	require.Equal(t, 1, n)
}
