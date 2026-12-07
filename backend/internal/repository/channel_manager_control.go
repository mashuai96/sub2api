package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

const channelControlProjection = `SELECT a.id,a.name,a.platform,a.type,a.status,a.ai_ops_revision,a.priority,a.concurrency,a.schedulable,
 (a.status='active' AND (a.expires_at IS NULL OR a.expires_at>NOW())
 AND (a.rate_limit_reset_at IS NULL OR a.rate_limit_reset_at<=NOW())
 AND (a.overload_until IS NULL OR a.overload_until<=NOW())
 AND (a.temp_unschedulable_until IS NULL OR a.temp_unschedulable_until<=NOW())),
 (a.parent_account_id IS NOT NULL OR COALESCE(a.extra,'{}') ? 'auto_config_concurrency'
 OR COALESCE(a.extra,'{}') ? 'quality_model_isolation' OR COALESCE(a.extra,'{}') ? 'openai_two_fa_admission'
 OR EXISTS(SELECT 1 FROM ai_ops_controls c WHERE c.account_id=a.id AND (c.ai_paused OR c.owner_action_id IS NOT NULL))
 OR EXISTS(SELECT 1 FROM ai_ops_policy p WHERE p.config->>'mode'<>'disabled' AND p.config->>'halted'='false' AND p.config->'accounts' @> jsonb_build_array(a.id))
 OR EXISTS(SELECT 1 FROM scheduled_test_plans p WHERE p.account_id=a.id AND p.pelican_config->'quality' IS NOT NULL)
 OR EXISTS(SELECT 1 FROM account_schedulable_timers t WHERE t.account_id=a.id AND t.status='pending')
 OR EXISTS(SELECT 1 FROM account_performance_monitors m WHERE m.account_id=a.id AND (m.paused OR m.config->>'enabled'='true'))),
 COALESCE((SELECT array_agg(ag.group_id ORDER BY ag.group_id) FROM account_groups ag JOIN groups g ON g.id=ag.group_id WHERE ag.account_id=a.id AND g.deleted_at IS NULL),'{}'),
 md5(COALESCE(a.extra->'provider_binding'->>'provider_id',NULLIF(a.credentials->>'base_url',''),a.credentials->>'chatgpt_account_id','unknown')),
 COALESCE(c.owner::text,''),COALESCE(c.mode,''),COALESCE(c.expected_revision,0),COALESCE(c.baseline_priority,a.priority),c.lease_until,c.last_adjusted_at
 FROM accounts a LEFT JOIN channel_manager_controls c ON c.account_id=a.id WHERE a.deleted_at IS NULL `

func (r *accountRepository) ChannelControlReceipt(ctx context.Context, operation, owner string) (service.ChannelControlAccount, error) {
	var out service.ChannelControlAccount
	if !service.ValidChannelControlID(operation) || !service.ValidChannelControlID(owner) {
		return out, service.ErrChannelControlBlocked
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	var raw []byte
	if err := scanSingleRow(ctx, r.sql, `SELECT result FROM channel_manager_commands WHERE operation_id=$1 AND owner=$2`, []any{operation, owner}, &raw); err != nil {
		return out, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, err
	}
	if out.Revision == 0 && out.ID > 0 {
		rows, err := readChannelControlAccounts(ctx, r.sql, []int64{out.ID}, false)
		if err != nil {
			return out, err
		}
		if len(rows) != 1 || rows[0].Owner != owner {
			return out, service.ErrChannelControlConflict
		}
		return rows[0], nil
	}
	return out, nil
}

func readChannelControlAccounts(ctx context.Context, db sqlExecutor, ids []int64, lock bool) ([]service.ChannelControlAccount, error) {
	query := channelControlProjection
	args := []any{}
	if ids != nil {
		query += " AND a.id=ANY($1)"
		args = append(args, pq.Array(ids))
	}
	query += " ORDER BY a.id LIMIT 501"
	if lock {
		query += " FOR UPDATE OF a"
	}
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []service.ChannelControlAccount{}
	for rows.Next() {
		var a service.ChannelControlAccount
		if err = rows.Scan(&a.ID, &a.Name, &a.Platform, &a.Type, &a.Status, &a.Revision, &a.Priority, &a.Concurrency, &a.Schedulable, &a.Eligible, &a.ExternalControl, pq.Array(&a.Groups), &a.Domain, &a.Owner, &a.Mode, &a.ExpectedRevision, &a.BaselinePriority, &a.LeaseUntil, &a.LastAdjustedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	if len(out) > 500 {
		return nil, service.ErrChannelControlBlocked
	}
	return out, rows.Err()
}

func (r *accountRepository) ChannelControlList(ctx context.Context) ([]service.ChannelControlAccount, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return readChannelControlAccounts(ctx, r.sql, nil, false)
}

func validateAdaptiveControl(c service.ChannelControlCommand, a service.ChannelControlAccount, peers []service.ChannelControlAccount, now time.Time) error {
	if a.Mode != "auto" || a.LeaseUntil == nil || !a.LeaseUntil.After(now) || !a.Eligible || !a.Schedulable || len(a.Groups) != 1 || a.ExternalControl {
		return service.ErrChannelControlBlocked
	}
	if c.ObservedAt == nil || c.ObservedAt.After(now.Add(5*time.Second)) || now.Sub(*c.ObservedAt) > 2*time.Minute || (a.LastAdjustedAt != nil && c.ObservedAt.Sub(*a.LastAdjustedAt) < 10*time.Minute) {
		return service.ErrChannelControlBlocked
	}
	if c.Priority == nil || *c.Priority < a.BaselinePriority || *c.Priority > a.BaselinePriority+50 || *c.Priority == a.Priority || *c.Priority > a.Priority+10 || *c.Priority < a.Priority-10 {
		return service.ErrChannelControlBlocked
	}
	if *c.Priority > a.Priority {
		fallback := false
		for _, p := range peers {
			if p.ID != a.ID && slices.Contains(c.FallbackIDs, p.ID) && p.Eligible && p.Schedulable && p.Concurrency > 0 && !p.ExternalControl && p.Domain != a.Domain && slices.Equal(p.Groups, a.Groups) {
				fallback = true
			}
		}
		if !fallback {
			return service.ErrChannelControlBlocked
		}
	}
	return nil
}

func (r *accountRepository) ChannelControlApply(ctx context.Context, in service.ChannelControlCommand, actor int64) (service.ChannelControlAccount, error) {
	var zero service.ChannelControlAccount
	if err := service.ValidateChannelControlCommand(in); err != nil {
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	tx, err := r.aiOpsTx(ctx)
	if err != nil {
		return zero, err
	}
	defer tx.Rollback()
	raw, _ := json.Marshal(in)
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	var savedHash string
	var saved []byte
	err = tx.QueryRowContext(ctx, `SELECT request_hash,result FROM channel_manager_commands WHERE operation_id=$1 AND owner=$2`, in.OperationID, in.Owner).Scan(&savedHash, &saved)
	if err == nil {
		if savedHash != hash {
			return zero, service.ErrChannelControlConflict
		}
		err = json.Unmarshal(saved, &zero)
		return zero, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return zero, err
	}
	ids := append([]int64{in.AccountID}, in.FallbackIDs...)
	accounts, err := readChannelControlAccounts(ctx, tx, ids, true)
	if err != nil {
		return zero, err
	}
	var current service.ChannelControlAccount
	for _, a := range accounts {
		if a.ID == in.AccountID {
			current = a
		}
	}
	if current.ID == 0 {
		return zero, service.ErrChannelControlConflict
	}
	if in.Action == "release" {
		if current.Owner != in.Owner {
			return zero, service.ErrChannelControlConflict
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM channel_manager_controls WHERE account_id=$1 AND owner=$2`, current.ID, in.Owner)
	} else {
		if current.Revision != in.ExpectedRevision || current.ExternalControl {
			return zero, service.ErrChannelControlConflict
		}
		if in.Action == "bind" {
			if current.Owner != "" && current.Owner != in.Owner {
				return zero, service.ErrChannelControlConflict
			}
			if in.Mode == "auto" && (!current.Eligible || !current.Schedulable || len(current.Groups) != 1) {
				return zero, service.ErrChannelControlBlocked
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO channel_manager_controls(account_id,owner,mode,expected_revision,baseline_priority) VALUES($1,$2,$3,$4,$5) ON CONFLICT(account_id) DO UPDATE SET mode=EXCLUDED.mode,expected_revision=EXCLUDED.expected_revision,baseline_priority=EXCLUDED.baseline_priority,lease_until=now(),last_adjusted_at=NULL,updated_at=now()`, current.ID, in.Owner, in.Mode, current.Revision, current.Priority)
		} else {
			if current.Owner != in.Owner || current.ExpectedRevision != current.Revision {
				return zero, service.ErrChannelControlConflict
			}
			switch in.Action {
			case "mode":
				if in.Mode == "auto" && (!current.Eligible || !current.Schedulable || len(current.Groups) != 1) {
					return zero, service.ErrChannelControlBlocked
				}
				_, err = tx.ExecContext(ctx, `UPDATE channel_manager_controls SET mode=$2,lease_until=now() WHERE account_id=$1`, current.ID, in.Mode)
			case "lease":
				if current.Mode != "auto" {
					return zero, service.ErrChannelControlBlocked
				}
				_, err = tx.ExecContext(ctx, `UPDATE channel_manager_controls SET lease_until=now()+interval '120 seconds' WHERE account_id=$1`, current.ID)
			case "adaptive", "restore", "update":
				priority, concurrency, schedulable := current.Priority, current.Concurrency, current.Schedulable
				if in.Priority != nil {
					priority = *in.Priority
				}
				if in.Concurrency != nil {
					concurrency = *in.Concurrency
				}
				if in.Schedulable != nil {
					schedulable = *in.Schedulable
				}
				if in.Action == "restore" {
					priority = current.BaselinePriority
				}
				if in.Action == "adaptive" {
					var daily int
					if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM channel_manager_commands WHERE account_id=$1 AND action='adaptive' AND created_at>now()-interval '24 hours'`, current.ID).Scan(&daily); err != nil {
						return zero, err
					}
					if daily >= 12 {
						return zero, service.ErrChannelControlBlocked
					}
					if err = validateAdaptiveControl(in, current, accounts, time.Now()); err != nil {
						return zero, err
					}
				}
				// Never clear a cooldown, authentication failure or another controller's pause.
				if schedulable && !current.Eligible {
					return zero, service.ErrChannelControlBlocked
				}
				_, err = tx.ExecContext(ctx, `UPDATE accounts SET priority=$2,concurrency=$3,schedulable=$4,updated_at=NOW() WHERE id=$1 AND ai_ops_revision=$5`, current.ID, priority, concurrency, schedulable, current.Revision)
				if err == nil && in.Action == "update" {
					_, err = tx.ExecContext(ctx, `UPDATE channel_manager_controls SET baseline_priority=$2,mode='manual',lease_until=now(),last_adjusted_at=NULL WHERE account_id=$1`, current.ID, priority)
				}
				if err == nil && (in.Action == "adaptive" || in.Action == "restore") {
					_, err = tx.ExecContext(ctx, `UPDATE channel_manager_controls SET last_adjusted_at=now() WHERE account_id=$1`, current.ID)
				}
			}
		}
	}
	if err != nil {
		return zero, err
	}
	if in.Action != "lease" {
		// Fence requests prepared before a mode change, release or rebind, including
		// changes that did not alter a scheduling number.
		_, err = tx.ExecContext(ctx, `UPDATE accounts SET ai_ops_revision=ai_ops_revision+1 WHERE id=$1`, current.ID)
		if err == nil {
			_, err = tx.ExecContext(ctx, `INSERT INTO scheduler_outbox(event_type,account_id,payload) VALUES('account_changed',$1,'{"channel_manager":true}')`, current.ID)
		}
	}
	if err == nil {
		_, err = tx.ExecContext(ctx, `UPDATE channel_manager_controls SET expected_revision=(SELECT ai_ops_revision FROM accounts WHERE id=$1),updated_at=now() WHERE account_id=$1`, current.ID)
	}
	if err != nil {
		return zero, err
	}
	rows, err := readChannelControlAccounts(ctx, tx, []int64{current.ID}, false)
	if err != nil || len(rows) != 1 {
		return zero, service.ErrChannelControlConflict
	}
	result, _ := json.Marshal(rows[0])
	// Renewals are idempotent but do not produce permanent minute-by-minute audit.
	if in.Action != "lease" {
		_, err = tx.ExecContext(ctx, `INSERT INTO channel_manager_commands(operation_id,owner,account_id,action,request_hash,result,actor_id) VALUES($1,$2,$3,$4,$5,$6,$7)`, in.OperationID, in.Owner, current.ID, in.Action, hash, string(result), actor)
	}
	if err != nil {
		return zero, err
	}
	if err = tx.Commit(); err != nil {
		return zero, err
	}
	if r.schedulerCache != nil {
		r.syncSchedulerAccountSnapshotDetached(ctx, current.ID)
	}
	return rows[0], nil
}
