package extractionrisk

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// One script updates and trims a server-ID window; exact prompt hashes dedupe
// semantic samples across keys, client IDs and gateway retries. No prompt text.
var observeScript = redis.NewScript(`
local t=redis.call('TIME'); local now=tonumber(t[1])*1000+math.floor(tonumber(t[2])/1000)
local started=tonumber(ARGV[5]); if started<=0 then started=now end
if started<now-900000 then return {0,0,{}} end
redis.call('ZADD',KEYS[1],started,ARGV[1]); redis.call('ZREMRANGEBYSCORE',KEYS[1],'-inf',now-900000)
redis.call('ZREMRANGEBYRANK',KEYS[1],0,-300002); redis.call('PEXPIRE',KEYS[1],960000)
if ARGV[2]~='' then
 redis.call('ZADD',KEYS[2],'NX',started,ARGV[2]); redis.call('HSET',KEYS[3],ARGV[2],ARGV[3])
 local expired=redis.call('ZRANGEBYSCORE',KEYS[2],'-inf',now-900000)
 for _,id in ipairs(expired) do redis.call('HDEL',KEYS[3],id) end
 redis.call('ZREMRANGEBYSCORE',KEYS[2],'-inf',now-900000)
 local excess=redis.call('ZRANGE',KEYS[2],0,-1001)
 for _,id in ipairs(excess) do redis.call('HDEL',KEYS[3],id); redis.call('ZREM',KEYS[2],id) end
 redis.call('PEXPIRE',KEYS[2],960000); redis.call('PEXPIRE',KEYS[3],960000)
end
local count5=redis.call('ZCOUNT',KEYS[1],now-300000,'+inf'); local count15=redis.call('ZCARD',KEYS[1])
local evaluate=redis.call('SET',KEYS[4],'1','NX','EX',ARGV[4])
if not evaluate then return {count5,count15,{}} end
return {count5,count15,redis.call('HVALS',KEYS[3])}
`)

func (m *Manager) observe(ctx context.Context, p Policy, user int64, id string, f Features, startedAt ...time.Time) error {
	return m.observeSubject(ctx, p, user, 0, 0, id, f, startedAt...)
}

func (m *Manager) observeSubject(ctx context.Context, p Policy, user, key, account int64, id string, f Features, startedAt ...time.Time) error {
	if m.redis == nil {
		return fmt.Errorf("risk evidence store unavailable")
	}
	prefix := "extraction:v1:{" + strconv.FormatInt(user, 10) + "}:" + strconv.FormatInt(p.Revision, 10) + ":"
	if p.Pinning() {
		prefix += "key:" + strconv.FormatInt(key, 10) + ":"
	}
	exact := ""
	if f.Eligible {
		exact = f.Exact
	}
	started := int64(0)
	if len(startedAt) > 0 {
		started = startedAt[0].UnixMilli()
	}
	result, err := observeScript.Run(ctx, m.redis, []string{prefix + "requests", prefix + "samples", prefix + "features", prefix + "evaluation"}, id, exact, encode(f), p.EvaluationSeconds, started).Slice()
	if err != nil {
		return err
	}
	rows, ok := result[2].([]interface{})
	if !ok || len(rows) == 0 {
		return nil
	}
	samples := make([]Features, 0, len(rows))
	for _, raw := range rows {
		text, ok := raw.(string)
		if !ok {
			continue
		}
		f := Features{}
		if json.Unmarshal([]byte(text), &f) == nil {
			samples = append(samples, f)
		}
	}
	e := Evaluate(p, int(result[0].(int64)), int(result[1].(int64)), samples)
	return m.persistSubjectEvidence(ctx, p, user, key, account, e)
}

func dayStart(now time.Time) time.Time {
	zone := time.FixedZone("Asia/Shanghai", 8*3600)
	local := now.In(zone)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, zone)
}

func minPositive(a, b int) int {
	if a == 0 {
		return b
	}
	if b == 0 {
		return a
	}
	return min(a, b)
}
func tighter(a, b Limits) Limits {
	out := Limits{RPM: minPositive(a.RPM, b.RPM), Concurrency: minPositive(a.Concurrency, b.Concurrency), DailyRequests: minPositive(a.DailyRequests, b.DailyRequests), UnknownOutputReservation: max(a.UnknownOutputReservation, b.UnknownOutputReservation)}
	if a.DailyOutputTokens == 0 {
		out.DailyOutputTokens = b.DailyOutputTokens
	} else if b.DailyOutputTokens == 0 {
		out.DailyOutputTokens = a.DailyOutputTokens
	} else {
		out.DailyOutputTokens = min(a.DailyOutputTokens, b.DailyOutputTokens)
	}
	return out
}

// The admission ledger is PostgreSQL-authoritative. A per-user transaction lock
// makes limits atomic across processes; Redis loss cannot replenish a quota.
// Unfinished rows survive a crash and conservatively retain concurrency/output
// reservations until an operator verifies the request has ended.
func (m *Manager) reserve(ctx context.Context, permit *Permit, l Limits) error {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", -int64(740000000000)-permit.UserID); err != nil {
		return err
	}
	var minute, daily, active int
	var output int64
	now := time.Now()
	start := dayStart(now)
	err = tx.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE created_at>now()-interval '60 seconds'),
        count(*) FILTER(WHERE created_at>=$2),
        coalesce(sum(coalesce(used_output,reserved_output)) FILTER(WHERE created_at>=$2),0),
        count(*) FILTER(WHERE finished_at IS NULL)
        FROM extraction_risk_admissions WHERE user_id=$1 AND (created_at>=LEAST($2,now()-interval '60 seconds') OR finished_at IS NULL)`, permit.UserID, start).Scan(&minute, &daily, &output, &active)
	if err != nil {
		return err
	}
	if l.RPM > 0 && minute >= l.RPM {
		return Limited("extraction_rpm_limited", 60)
	}
	if l.Concurrency > 0 && active >= l.Concurrency {
		return Limited("extraction_concurrency_limited", 5)
	}
	reset := int(start.Add(24 * time.Hour).Sub(now).Seconds())
	if l.DailyRequests > 0 && daily >= l.DailyRequests {
		return Limited("extraction_daily_requests_limited", reset)
	}
	if l.DailyOutputTokens > 0 {
		permit.ReservedOutput = permit.Features.MaxOutput
		if permit.ReservedOutput <= 0 {
			permit.ReservedOutput = l.UnknownOutputReservation
		}
		if permit.ReservedOutput <= 0 || permit.ReservedOutput > l.DailyOutputTokens-output {
			return Limited("extraction_output_budget_limited", reset)
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO extraction_risk_admissions(id,user_id,group_id,target_group_id,action_id,policy_revision,reserved_output) VALUES($1,$2,$3,$4,$5,$6,$7)`, permit.ID, permit.UserID, permit.GroupID, permit.TargetGroupID, permit.ActionID, permit.Policy.Revision, permit.ReservedOutput)
	if err != nil {
		return err
	}
	return tx.Commit()
}
