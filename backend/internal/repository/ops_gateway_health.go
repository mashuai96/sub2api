package repository

import (
	"context"
	"encoding/json"
	"time"
)

// Single bounded read; no fanout to usage history, request payloads or accounts.
const gatewayHealthSQL = `WITH recent AS MATERIALIZED (
 SELECT created_at,coalesce(group_id,0) AS group_id, coalesce(account_id,0) AS account_id,coalesce(api_key_id,0) AS key_id,
 CASE WHEN length(model)<=64 AND model ~ '^[A-Za-z0-9_./:+-]+$' AND model !~* '^(sk-|eyJ)' THEN model ELSE 'other' END AS model,
 status_code AS status,report_metadata->>'wire_status' AS wire,upstream_status_code AS upstream,
 error_type,left(error_message,100) AS msg, coalesce(user_agent ILIKE '%monitor%',false) AS monitor,
 upstream_errors->-1->>'reason' AS upstream_reason,left(upstream_errors->-1->>'detail',256) AS detail
 FROM ops_error_logs WHERE created_at>=$1 AND created_at<$2
 ORDER BY created_at DESC LIMIT 25001
), classified AS MATERIALIZED (
 SELECT created_at,group_id,account_id,key_id,model,monitor,
 CASE
 WHEN error_type='clarification_required' THEN 'clarification'
 WHEN error_type='delivery_error' THEN 'delivery_failed'
 WHEN status BETWEEN 200 AND 299 AND msg LIKE 'Recovered %' THEN 'recovered'
 WHEN status BETWEEN 200 AND 299 THEN 'unconfirmed'
 WHEN status BETWEEN 500 AND 599 AND wire='200' THEN 'stream_5xx'
 WHEN status BETWEEN 500 AND 599 AND wire ~ '^5[0-9][0-9]$' THEN 'http_5xx'
 WHEN status BETWEEN 500 AND 599 THEN 'other_5xx'
 WHEN status=409 THEN 'conflict'
 WHEN status=429 THEN 'limited'
 WHEN error_type IN ('policy_cooldown','policy_violation','content_policy_violation','cyber_policy') THEN 'policy'
 WHEN status IN (401,403) THEN 'access'
 WHEN status=499 THEN 'cancelled'
 ELSE 'other' END AS outcome,
 CASE
 WHEN upstream=409 AND detail LIKE '%group_absent%' THEN 'group_absent'
 WHEN upstream=409 AND detail LIKE '%owner_route_unavailable%' THEN 'owner_route_unavailable'
 WHEN upstream=409 AND detail LIKE '%owner_quota_exhausted%' THEN 'owner_quota_exhausted'
 WHEN upstream_reason IN ('account_selection_timeout','scheduler_queue_full','request_memory_capacity','no_available_account','acx_upstream_wait_exhausted','account_pool_concurrency_saturated','account_pool_usage_limit_reached','api_key_quota_exhausted','pool_rpm_limit_reached','model_not_allowed','invalid_encrypted_content','upstream_400','model_not_found','unsupported_model') THEN upstream_reason
 WHEN status=429 AND msg LIKE 'Too many pending requests%' THEN 'gateway_queue_full'
 WHEN status=429 AND msg LIKE 'API key wait queue is full%' THEN 'api_key_queue_full'
 WHEN status=429 AND upstream=429 THEN 'upstream_429'
 WHEN upstream=409 THEN 'history'
 WHEN status=409 THEN 'conflict'
 WHEN msg LIKE 'Upstream account selection timed out.%' THEN 'account_selection_timeout'
 WHEN upstream BETWEEN 400 AND 599 THEN 'upstream_' || upstream::text
 ELSE 'other' END AS reason
 FROM recent ORDER BY created_at DESC LIMIT 25000
), ranks AS (
 SELECT group_id,account_id,key_id,model,reason,outcome,count(*) AS events, count(*) FILTER(WHERE monitor) AS monitor, max(created_at) AS last_at
 FROM classified GROUP BY 1,2,3,4,5,6 ORDER BY events DESC,last_at DESC LIMIT 30
), pending AS (
 SELECT created_at,coalesce(account_id,0) AS account_id,coalesce(api_key_id,0) AS key_id,
 CASE WHEN extra->>'group_id' ~ '^[0-9]{1,16}$' THEN (extra->>'group_id')::bigint ELSE 0 END AS group_id,
 left(md5(nullif(request_id,'')),12) AS fingerprint,
 extra->>'upstream_status' AS status
 FROM ops_system_logs WHERE created_at>=$1 AND created_at<$2 AND level='error' AND component='handler.gateway.messages'
 AND message='gateway.upstream_usage_unsettled' AND extra->>'upstream_accepted'='true' AND extra->>'upstream_status' ~ '^2[0-9][0-9]$'
 ORDER BY created_at DESC LIMIT 101
)
SELECT json_build_object(
 'truncated',(SELECT count(*)>25000 FROM recent),
 'events',(SELECT count(*) FROM classified),
 'monitor',(SELECT count(*) FROM classified WHERE monitor),
 'counts',coalesce((SELECT json_object_agg(outcome,n) FROM (SELECT outcome,count(*) n FROM classified GROUP BY 1) c),'{}'::json),
 'routes',coalesce((SELECT json_agg(ranks) FROM ranks),'[]'::json),
 'pending',coalesce((SELECT json_agg(p) FROM (SELECT * FROM pending ORDER BY created_at DESC LIMIT 100) p),'[]'::json),
 'pending_truncated',(SELECT count(*)>100 FROM pending)
) AS data`

func (r *opsRepository) ReadGatewayHealth(ctx context.Context, from, to time.Time) (json.RawMessage, error) {
	var raw []byte
	err := r.db.QueryRowContext(ctx, gatewayHealthSQL, from, to).Scan(&raw)
	return json.RawMessage(raw), err
}
