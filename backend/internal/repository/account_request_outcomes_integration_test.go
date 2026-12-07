//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestAccountRequestOutcomesPostgresFinalStates(t *testing.T) {
	tx := testEntTx(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	since := now.Add(-time.Hour)
	const account int64 = 987654321
	ids := []int64{account, account + 1}
	prefix := uuid.NewString()
	add := func(name string, at time.Time, changes map[string]any) {
		d := map[string]any{"total_ms": 1000, "status": 200, "outcome": "success", "terminal": "completed", "body_complete": true, "client_disconnect": false, "downstream_error": false, "canceled": false}
		for k, v := range changes {
			d[k] = v
		}
		raw, err := json.Marshal(d)
		require.NoError(t, err)
		_, err = tx.ExecContext(ctx, `INSERT INTO request_connection_traces(trace_id,started_at,request_id,client_request_id,user_id,api_key_id,account_id,path,stream,detail) VALUES($1,$2,$3,'',0,0,$4,'/v1/responses',true,$5::jsonb)`, uuid.NewString(), at, prefix+name, account, string(raw))
		require.NoError(t, err)
	}
	at := now.Add(-time.Minute)
	add("completed", since, nil)
	add("cleanup-canceled", at, map[string]any{"canceled": true})
	add("recovered", at, nil)
	add("failed200", at, map[string]any{"outcome": "failed", "terminal": "failed"})
	add("failed502", at, map[string]any{"outcome": "failed", "terminal": "", "status": 502})
	add("policy", at, map[string]any{"outcome": "failed", "terminal": "", "status": 400})
	add("canceled", at, map[string]any{"client_disconnect": true, "outcome": "client_disconnected"})
	add("incomplete", at, map[string]any{"terminal": "incomplete", "outcome": ""})
	add("unknown", at, map[string]any{"outcome": "", "terminal": ""})
	add("duplicate", at, nil)
	add("duplicate", at, nil)
	add("invalid-duration", at, map[string]any{"total_ms": "NaN"})
	add("not-finished-at-cutoff", now.Add(-time.Second), map[string]any{"total_ms": 2000})
	add("outside", since.Add(-time.Second), nil)
	add("future", now.Add(time.Second), nil)
	_, err := tx.ExecContext(ctx, `INSERT INTO ops_error_logs(request_id,account_id,created_at,error_phase,error_type,status_code,error_owner,is_business_limited) VALUES($1,$2,$3,'request','policy_cooldown',400,'provider',true),($4,$2,$3,'upstream','upstream_error',200,'provider',false)`, prefix+"policy", account, at.Add(time.Second), prefix+"recovered")
	require.NoError(t, err)
	got, err := readAccountRequestOutcomes(ctx, tx, ids, since, now)
	require.NoError(t, err)
	m := got[account]
	require.EqualValues(t, 12, m.Total)
	require.EqualValues(t, 6, m.Known)
	require.EqualValues(t, 3, m.Failures)
	require.EqualValues(t, 1, m.PolicyRejections)
	require.EqualValues(t, 1, m.StreamFailures)
	require.EqualValues(t, 1, m.Canceled)
	require.EqualValues(t, 1, m.Incomplete)
	require.EqualValues(t, 4, m.Unknown)
	require.Equal(t, 50.0, *m.Percent)
	require.Nil(t, got[account+1].Percent)
	require.Zero(t, got[account+1].Total)
}
