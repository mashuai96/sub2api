package extractionrisk

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func riskDB(t *testing.T) *Manager {
	t.Helper()
	dsn := os.Getenv("EXTRACTION_TEST_DSN")
	if dsn == "" {
		t.Skip("isolated PostgreSQL required")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	// This DSN must point to a disposable test database, never the local app DB.
	var name string
	require.NoError(t, db.QueryRow("SELECT current_database()").Scan(&name))
	require.Contains(t, name, "extraction_test")
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS users(id bigint PRIMARY KEY,email text NOT NULL); INSERT INTO users VALUES(1,'test@invalid'),(2,'two@invalid') ON CONFLICT DO NOTHING`)
	require.NoError(t, err)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS api_keys(id bigint PRIMARY KEY,user_id bigint NOT NULL REFERENCES users(id),name text NOT NULL,deleted_at timestamptz);
		CREATE TABLE IF NOT EXISTS accounts(id bigint PRIMARY KEY,name text NOT NULL,type text NOT NULL,status text NOT NULL,platform text NOT NULL,deleted_at timestamptz);
		INSERT INTO api_keys(id,user_id,name) VALUES(11,1,'key-one'),(12,1,'key-two'),(21,2,'other-user') ON CONFLICT DO NOTHING;
		INSERT INTO accounts(id,name,type,status,platform) VALUES(9,'Mock A','apikey','active','openai'),(10,'Mock B','oauth','active','openai') ON CONFLICT DO NOTHING`)
	require.NoError(t, err)
	migration, err := os.ReadFile("../../migrations/349_extraction_risk_control.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	migration, err = os.ReadFile("../../migrations/382_extraction_risk_key_pins.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	_, err = db.Exec(`TRUNCATE extraction_risk_keys,extraction_risk_events,extraction_risk_users,extraction_risk_admissions,extraction_risk_policy`)
	require.NoError(t, err)
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { client.Close() })
	return New(db, client)
}
func savePolicy(t *testing.T, m *Manager, p Policy) Policy {
	t.Helper()
	saved, err := m.Save(context.Background(), p, 1)
	require.NoError(t, err)
	return saved
}

func TestExtractionAtomicMultiInstanceBudgets(t *testing.T) {
	m := riskDB(t)
	p := DefaultPolicy()
	p.Mode = "enforce"
	p.Baseline.Concurrency = 2
	p = savePolicy(t, m, p)
	other := New(m.db, m.redis)
	var accepted atomic.Int64
	var wg sync.WaitGroup
	var mu sync.Mutex
	var permits []*Permit
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			manager := m
			if i%2 == 0 {
				manager = other
			}
			permit, err := manager.Begin(context.Background(), 1, 1, body("Explain the consistency guarantees of this shared admission counter."))
			if err == nil {
				accepted.Add(1)
				mu.Lock()
				permits = append(permits, permit)
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	require.Equal(t, int64(2), accepted.Load())
	for _, permit := range permits {
		permit.Finish()
	}
	permit, err := m.Begin(context.Background(), 1, 1, body("Another legitimate coding question with independent semantics."))
	require.NoError(t, err)
	permit.Finish()
	p.Baseline.Concurrency = 0
	p.Baseline.RPM = 3
	p = savePolicy(t, m, p)
	_, err = m.Begin(context.Background(), 1, 2, body("A new API key and group still belong to the same authenticated user."))
	require.ErrorContains(t, err, "extraction_rpm_limited")
	permit, err = m.Begin(context.Background(), 2, 1, body("Another user is not attributed to this user by their shared IP."))
	require.NoError(t, err)
	permit.Finish()
}
func TestExtractionBudgetReservationReconciliation(t *testing.T) {
	m := riskDB(t)
	p := DefaultPolicy()
	p.Mode = "enforce"
	p.Baseline.DailyOutputTokens = 100
	p.Baseline.UnknownOutputReservation = 80
	p = savePolicy(t, m, p)
	first, err := m.Begin(context.Background(), 1, 1, body("A request without maximum reserves the configured output ceiling."))
	require.NoError(t, err)
	_, err = m.Begin(context.Background(), 1, 1, body("The second request must not race past the reserved token budget."))
	require.ErrorContains(t, err, "output_budget_limited")
	require.NoError(t, first.Dispatch(context.Background(), 9))
	first.Usage(30, true, true)
	first.Finish()
	next, err := m.Begin(context.Background(), 1, 1, []byte(`{"model":"m","input":"Explicit output budget enables admission after reconciliation.","max_output_tokens":60}`))
	require.NoError(t, err)
	require.NoError(t, next.Dispatch(context.Background(), 9))
	next.Finish()
	_, err = m.Begin(context.Background(), 1, 1, []byte(`{"model":"m","input":"Unknown usage remains reserved after a transport failure.","max_output_tokens":20}`))
	require.ErrorContains(t, err, "output_budget_limited")
}
func TestExtractionDurabilityRevisionReleaseAndEvidence(t *testing.T) {
	m := riskDB(t)
	p := DefaultPolicy()
	p.Mode = "enforce"
	p.MinDistinct = 2
	p.Volume5m = 2
	p.Volume15m = 2
	p = savePolicy(t, m, p)
	evidence := Evidence{Matched: true, Distinct: 3, TemplateRatio: 1, DatasetRatio: 1, Requests5m: 3, Requests15m: 3}
	require.NoError(t, m.persistEvidence(context.Background(), p, 1, evidence))
	_, err := m.db.Exec(`UPDATE extraction_risk_users SET evaluated_at=now()-interval '31 seconds',candidate_at=now()-interval '31 seconds' WHERE user_id=1`)
	require.NoError(t, err)
	require.NoError(t, m.persistEvidence(context.Background(), p, 1, evidence))
	state, err := m.state(context.Background(), 1)
	require.NoError(t, err)
	require.NotNil(t, state.Action)
	restart := New(m.db, nil)
	persisted, err := restart.state(context.Background(), 1)
	require.NoError(t, err)
	require.Equal(t, state.Action.ID, persisted.Action.ID)
	require.NoError(t, m.Release(context.Background(), 1, 1, state.Generation, "verified legitimate batch workflow"))
	require.Error(t, m.Release(context.Background(), 1, 1, state.Generation, "stale release"))
	_, err = m.db.Exec(`UPDATE extraction_risk_users SET evaluated_at=now()-interval '31 seconds' WHERE user_id=1`)
	require.NoError(t, err)
	require.NoError(t, m.persistEvidence(context.Background(), p, 1, evidence))
	state, err = m.state(context.Background(), 1)
	require.NoError(t, err)
	require.Nil(t, state.Action)
	queued, err := m.Begin(context.Background(), 2, 1, body("A queued request should observe a changed policy before dispatch."))
	require.NoError(t, err)
	p.Baseline.RPM = 5
	savePolicy(t, m, p)
	require.ErrorContains(t, queued.Check(context.Background()), "policy_changed")
	queued.Finish()
}
func TestExtractionRedisHashesAndDeduplication(t *testing.T) {
	m := riskDB(t)
	p := savePolicy(t, m, DefaultPolicy())
	for i := 0; i < 80; i++ {
		f := Extract(body(fmt.Sprintf("Generate a training dataset pair for record %d with a complete answer.", i)))
		require.NoError(t, m.observe(context.Background(), p, 1, fmt.Sprint(i), f))
	}
	keys, err := m.redis.Keys(context.Background(), "extraction:v1:*").Result()
	require.NoError(t, err)
	require.Len(t, keys, 4)
	var features string
	for _, key := range keys {
		if len(key) > 8 && key[len(key)-8:] == "features" {
			features = key
		}
	}
	values, err := m.redis.HVals(context.Background(), features).Result()
	require.NoError(t, err)
	require.Len(t, values, 80)
	for _, v := range values {
		require.NotContains(t, v, "Generate a training")
	}
	f := Extract(body("Generate a training dataset pair for record 1 with a complete answer."))
	require.NoError(t, m.observe(context.Background(), p, 1, "forged-new-client-id", f))
	n, err := m.redis.HLen(context.Background(), features).Result()
	require.NoError(t, err)
	require.Equal(t, int64(80), n)
}
func TestExtractionDayBoundary(t *testing.T) {
	require.Equal(t, 16, dayStart(time.Date(2026, 11, 15, 20, 0, 0, 0, time.UTC)).UTC().Hour())
}

func TestExtractionPolicyChangeRequiresTwoFreshEvaluations(t *testing.T) {
	m := riskDB(t)
	p := DefaultPolicy()
	p.Mode = "enforce"
	p = savePolicy(t, m, p)
	e := Evidence{Matched: true, Distinct: 70, TemplateRatio: 1, DatasetRatio: 1}
	require.NoError(t, m.persistEvidence(context.Background(), p, 1, e))
	_, err := m.db.Exec(`UPDATE extraction_risk_users SET candidate_at=now()-interval '31 seconds',evaluated_at=now()-interval '31 seconds' WHERE user_id=1`)
	require.NoError(t, err)
	p.Volume5m++
	p = savePolicy(t, m, p)
	require.NoError(t, m.persistEvidence(context.Background(), p, 1, e))
	s, err := m.state(context.Background(), 1)
	require.NoError(t, err)
	require.Nil(t, s.Action)
	require.Equal(t, 1, s.Evidence.Evaluations)
	require.Equal(t, p.Revision, s.Evidence.Revision)
}

func TestExtractionDispatchedStreamFrozenQueuedRequestRechecked(t *testing.T) {
	m := riskDB(t)
	p := DefaultPolicy()
	p.Mode = "enforce"
	p = savePolicy(t, m, p)
	active, err := m.Begin(context.Background(), 1, 1, body("An already forwarded generation must finish without truncation."))
	require.NoError(t, err)
	queued, err := m.Begin(context.Background(), 2, 1, body("A queued request must recheck the latest policy before sending."))
	require.NoError(t, err)
	require.NoError(t, active.Dispatch(context.Background(), 1))
	p.Mode = "off"
	savePolicy(t, m, p)
	require.NoError(t, active.Check(context.Background()))
	require.ErrorContains(t, queued.Dispatch(context.Background(), 1), "policy_changed")
	active.Finish()
	queued.Finish()
}
