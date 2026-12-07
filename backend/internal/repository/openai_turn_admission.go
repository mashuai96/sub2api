package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	dbaccount "github.com/Wei-Shaw/sub2api/ent/account"
	dbaccountgroup "github.com/Wei-Shaw/sub2api/ent/accountgroup"
	dbproxy "github.com/Wei-Shaw/sub2api/ent/proxy"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

var _ service.OpenAITurnAdmissionReader = (*accountRepository)(nil)

// GetOpenAITurnAdmission reads only the fields needed to decide whether an
// already-selected OpenAI account may start another upstream turn. In
// particular, admission needs group IDs and their model restrictions, but not
// the complete group entities used by administration and scheduling views.
// Keeping that distinction avoids an otherwise redundant groups query on every
// turn, which is especially costly for a gateway Pod using a remote database.
//
// The transaction remains read-only and repeatable-read: a partial hydration
// must never combine an old account state with newer group membership.
func (r *accountRepository) GetOpenAITurnAdmission(ctx context.Context, id int64) (*service.Account, *service.Account, error) {
	snapshot, err := r.GetOpenAITurnAdmissionSnapshot(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	return snapshot.Account, snapshot.Parent, nil
}

// One statement supplies one PostgreSQL MVCC snapshot without BEGIN/COMMIT
// roundtrips. All soft-delete and observer predicates are explicit because
// this projection intentionally bypasses Ent's query interceptors.
const openAITurnAdmissionSQL = `WITH selected AS (
 SELECT id,parent_account_id FROM accounts WHERE id=$1 AND deleted_at IS NULL
)
SELECT row_to_json(a),row_to_json(p),
 COALESCE((SELECT json_agg(g ORDER BY g.priority,g.group_id) FROM account_groups g WHERE g.account_id=a.id),'[]'::json),
 (EXISTS(SELECT 1 FROM account_performance_monitors m WHERE m.account_id=a.id AND m.paused)
  OR EXISTS(SELECT 1 FROM ai_ops_controls c WHERE c.account_id=a.id AND c.ai_paused)),
 EXISTS(SELECT 1 FROM openai_auth_connection_policies c WHERE c.account_id=a.id AND c.enabled)
FROM accounts a LEFT JOIN proxies p ON p.id=a.proxy_id AND p.deleted_at IS NULL
WHERE a.deleted_at IS NULL AND (a.id IN (SELECT id FROM selected) OR a.id IN (SELECT parent_account_id FROM selected))
 AND (NOT $2::boolean OR EXISTS(SELECT 1 FROM account_groups o WHERE o.account_id=a.id AND o.group_id=ANY($3::bigint[])))`

func (r *accountRepository) GetOpenAITurnAdmissionSnapshot(ctx context.Context, id int64) (*service.OpenAITurnAdmissionSnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	// Older injected Ent-only repositories keep their tested transactional path.
	// Production repositories always have sql; an SQL failure never falls back.
	if r.sql == nil {
		account, parent, err := r.getOpenAITurnAdmissionLegacy(ctx, id)
		return &service.OpenAITurnAdmissionSnapshot{Account: account, Parent: parent}, err
	}
	groups, scoped := service.ObserverGroupIDs(ctx)
	rows, closeRows, err := observedQuery(ctx, r.sql, "sql_turn_admission", openAITurnAdmissionSQL, id, scoped, pq.Array(groups))
	if err != nil {
		return nil, err
	}
	defer closeRows()
	result := &service.OpenAITurnAdmissionSnapshot{IndependentControlsRead: true}
	accounts := make(map[int64]*service.Account, 2)
	for rows.Next() {
		var accountJSON, proxyJSON, groupsJSON []byte
		var paused, managed bool
		if err := rows.Scan(&accountJSON, &proxyJSON, &groupsJSON, &paused, &managed); err != nil {
			return nil, err
		}
		var entity dbent.Account
		if err := json.Unmarshal(accountJSON, &entity); err != nil {
			return nil, err
		}
		account := accountEntityToService(&entity)
		account.PerformancePaused = paused
		if len(proxyJSON) > 0 && string(proxyJSON) != "null" {
			var proxy dbent.Proxy
			if err := json.Unmarshal(proxyJSON, &proxy); err != nil {
				return nil, err
			}
			account.Proxy = proxyEntityToService(&proxy)
		}
		var memberships []dbent.AccountGroup
		if err := json.Unmarshal(groupsJSON, &memberships); err != nil {
			return nil, err
		}
		for _, group := range memberships {
			account.GroupIDs = append(account.GroupIDs, group.GroupID)
			account.AccountGroups = append(account.AccountGroups, service.AccountGroup{
				AccountID: group.AccountID, GroupID: group.GroupID, Priority: group.Priority,
				AllowedModels: service.NormalizeGroupAllowedModels(group.AllowedModels), CreatedAt: group.CreatedAt,
			})
		}
		accounts[account.ID] = account
		if account.ID == id {
			result.Account = account
			result.AuthConnectionsManaged = &managed
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if result.Account == nil {
		return nil, service.ErrAccountNotFound
	}
	if result.Account.IsShadow() {
		result.Parent = accounts[*result.Account.ParentAccountID]
		if result.Parent == nil {
			return nil, service.ErrAccountNotFound
		}
	}
	return result, nil
}

func (r *accountRepository) getOpenAITurnAdmissionLegacy(ctx context.Context, id int64) (*service.Account, *service.Account, error) {
	tx, err := r.client.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	reader := &accountRepository{client: tx.Client()}
	account, err := reader.getOpenAITurnAdmissionAccount(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	var parent *service.Account
	if account.IsShadow() {
		parent, err = reader.getOpenAITurnAdmissionAccount(ctx, *account.ParentAccountID)
		if err != nil {
			return nil, nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	return account, parent, nil
}

func (r *accountRepository) getOpenAITurnAdmissionAccount(ctx context.Context, id int64) (*service.Account, error) {
	m, err := observerAccountQuery(ctx, r.client.Account.Query()).Where(dbaccount.IDEQ(id)).Only(ctx)
	if err != nil {
		return nil, translatePersistenceError(err, service.ErrAccountNotFound, nil)
	}
	account := accountEntityToService(m)
	if account == nil {
		return nil, service.ErrAccountNotFound
	}
	// Keep independent pauses in repeatable-read exports; the service performs
	// another uncached authority read immediately before each actual send.
	paused, err := performancePaused(ctx, r.client, []int64{id})
	if err != nil {
		return nil, err
	}
	account.PerformancePaused = paused[id]

	if m.ProxyID != nil {
		proxies, err := r.client.Proxy.Query().Where(dbproxy.IDEQ(*m.ProxyID)).All(ctx)
		if err != nil {
			return nil, err
		}
		if len(proxies) > 0 {
			account.Proxy = proxyEntityToService(proxies[0])
		}
	}

	groups, err := r.client.AccountGroup.Query().
		Where(dbaccountgroup.AccountIDEQ(id)).
		Order(dbaccountgroup.ByPriority()).
		All(ctx)
	if err != nil {
		return nil, err
	}
	for _, group := range groups {
		account.GroupIDs = append(account.GroupIDs, group.GroupID)
		account.AccountGroups = append(account.AccountGroups, service.AccountGroup{
			AccountID:     group.AccountID,
			GroupID:       group.GroupID,
			Priority:      group.Priority,
			AllowedModels: service.NormalizeGroupAllowedModels(group.AllowedModels),
			CreatedAt:     group.CreatedAt,
		})
	}
	return account, nil
}
