package repository

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// Both predicates use indexed time ranges. Each request is counted once;
// duplicate traces remain ambiguous instead of inflating success or failures.
// A cancellation flag after a completed terminal can be normal cleanup.
const accountRequestOutcomesSQL = `
WITH traces AS MATERIALIZED (
 SELECT t.account_id,t.started_at,t.trace_id,t.request_id,t.stream,d.status,d.outcome,d.terminal,d.body_complete,d.client_disconnect,d.downstream_error,d.canceled,COALESCE(NULLIF(t.request_id,''),t.trace_id::text) AS identity,
  CASE WHEN jsonb_typeof(d.total_ms)='number' THEN
   CASE WHEN (d.total_ms#>>'{}')::numeric BETWEEN 0 AND 86400000
    THEN (d.total_ms#>>'{}')::double precision END END AS elapsed_ms
 FROM request_connection_traces t
 CROSS JOIN LATERAL jsonb_to_record(CASE WHEN jsonb_typeof(detail)='object' THEN detail ELSE '{}'::jsonb END) AS d(total_ms jsonb,status text,outcome text,terminal text,body_complete text,client_disconnect text,downstream_error text,canceled text)
 WHERE account_id=ANY($1) AND started_at >= $2 AND started_at < $3 AND source='application'
 AND (path LIKE '%/responses' OR path LIKE '%/responses/compact')
), numbered AS (
 SELECT t.*,count(*) OVER(PARTITION BY account_id,identity) copies,
 row_number() OVER(PARTITION BY account_id,identity ORDER BY started_at DESC,trace_id) ordinal
 FROM traces t
), policy AS MATERIALIZED (
 SELECT account_id,request_id,bool_or(error_type IN ('policy_cooldown','cyber_policy','content_policy') AND is_business_limited) rejected
 FROM ops_error_logs WHERE account_id=ANY($1) AND created_at >= $2 AND created_at < $3 AND request_id<>''
 GROUP BY account_id,request_id
), classified AS (
 SELECT t.account_id,t.stream,t.status status,CASE
 WHEN t.copies<>1 OR elapsed_ms IS NULL OR started_at + elapsed_ms * INTERVAL '1 millisecond' > $3 THEN 'unknown'
 WHEN t.client_disconnect='true' OR t.outcome='client_disconnected' OR t.status='499' THEN 'canceled'
 WHEN t.downstream_error='true' THEN 'failed'
 WHEN t.outcome='failed' OR t.terminal='failed' OR t.status ~ '^[45][0-9]{2}$'
  THEN CASE WHEN p.rejected THEN 'policy' ELSE 'failed' END
 WHEN t.terminal='incomplete' THEN 'incomplete'
 WHEN t.outcome='success' AND t.status ~ '^2[0-9]{2}$'
  AND (t.terminal='completed' OR (NOT t.stream AND t.body_complete='true')) THEN 'success'
 WHEN t.canceled='true' THEN 'canceled'
 ELSE 'unknown' END AS outcome
 FROM numbered t LEFT JOIN policy p ON p.account_id=t.account_id AND p.request_id=t.request_id
 WHERE t.ordinal=1
)
SELECT account_id,count(*),count(*) FILTER(WHERE outcome IN('success','failed','policy')),
 count(*) FILTER(WHERE outcome IN('failed','policy')),count(*) FILTER(WHERE outcome='policy'),
 count(*) FILTER(WHERE stream AND status='200' AND outcome IN('failed','policy')),
 count(*) FILTER(WHERE outcome='canceled'),count(*) FILTER(WHERE outcome='incomplete'),count(*) FILTER(WHERE outcome='unknown')
FROM classified GROUP BY account_id`

func readAccountRequestOutcomes(ctx context.Context, db sqlExecutor, ids []int64, since, until time.Time) (map[int64]*service.AccountRequestOutcomes, error) {
	out := make(map[int64]*service.AccountRequestOutcomes, len(ids))
	for _, id := range ids {
		out[id] = &service.AccountRequestOutcomes{Source: "persisted_responses_traces"}
	}
	rows, err := db.QueryContext(ctx, accountRequestOutcomesSQL, pq.Array(ids), since, until)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		m := &service.AccountRequestOutcomes{Source: "persisted_responses_traces"}
		if err := rows.Scan(&id, &m.Total, &m.Known, &m.Failures, &m.PolicyRejections, &m.StreamFailures, &m.Canceled, &m.Incomplete, &m.Unknown); err != nil {
			return nil, err
		}
		if m.Known > 0 {
			value := 100 * float64(m.Failures) / float64(m.Known)
			m.Percent = &value
		}
		out[id] = m
	}
	return out, rows.Err()
}
