//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestChannelControlPostgresCreateIsAtomicAndIdempotent(t *testing.T) {
	ctx := context.Background()
	var group int64
	require.NoError(t, integrationDB.QueryRow(`INSERT INTO groups(name,platform) VALUES($1,'openai') RETURNING id`, "channel-create-"+uuid.NewString()).Scan(&group))
	t.Cleanup(func() {
		_, _ = integrationDB.Exec(`DELETE FROM account_groups WHERE group_id=$1`, group)
		_, _ = integrationDB.Exec(`DELETE FROM groups WHERE id=$1`, group)
	})
	svc := service.NewAdminService(&config.Config{}, NewUserRepository(integrationEntClient, integrationDB), NewAdminGroupRepository(integrationEntClient, integrationDB), NewAdminAccountRepository(integrationEntClient, integrationDB, nil), nil, nil, nil, nil, nil, nil, nil, nil, nil, integrationEntClient, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	creator := svc.(interface {
		CreateChannelControlAccount(context.Context, service.ChannelControlCreate, map[string]any, map[string]any, int64) (int64, error)
	})
	in := service.ChannelControlCreate{OperationID: uuid.NewString(), Owner: uuid.NewString(), Name: "Synthetic channel", Platform: "openai", BaseURL: "https://fixture.invalid/v1", APIKey: "fixture-key-not-real", GroupID: group, Priority: 50, Concurrency: 5}
	credentials := map[string]any{"base_url": in.BaseURL, "api_key": in.APIKey}
	id, err := creator.CreateChannelControlAccount(ctx, in, credentials, map[string]any{}, 1)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = integrationDB.Exec(`DELETE FROM channel_manager_commands WHERE account_id=$1`, id)
		_, _ = integrationDB.Exec(`DELETE FROM scheduler_outbox WHERE account_id=$1`, id)
		_, _ = integrationDB.Exec(`DELETE FROM accounts WHERE id=$1`, id)
	})
	var schedulable bool
	var owner string
	require.NoError(t, integrationDB.QueryRow(`SELECT a.schedulable,c.owner::text FROM accounts a JOIN channel_manager_controls c ON c.account_id=a.id WHERE a.id=$1`, id).Scan(&schedulable, &owner))
	require.False(t, schedulable)
	require.Equal(t, in.Owner, owner)
	replay, err := creator.CreateChannelControlAccount(ctx, in, credentials, map[string]any{}, 1)
	require.NoError(t, err)
	require.Equal(t, id, replay)
	in.Name = "different"
	_, err = creator.CreateChannelControlAccount(ctx, in, credentials, map[string]any{}, 1)
	require.ErrorIs(t, err, service.ErrChannelControlConflict)
}

func TestChannelControlPostgresOwnershipAndReplay(t *testing.T) {
	ctx := context.Background()
	r := &accountRepository{sql: integrationDB}
	id := aiOpsIntegrationAccount(t)
	_, err := integrationDB.Exec(`UPDATE accounts SET type='apikey',priority=50,credentials='{"base_url":"https://fixture-a.invalid"}' WHERE id=$1`, id)
	require.NoError(t, err)
	var group int64
	require.NoError(t, integrationDB.QueryRow(`INSERT INTO groups(name,platform) VALUES($1,'openai') RETURNING id`, fmt.Sprintf("channel-manager-%d", id)).Scan(&group))
	t.Cleanup(func() {
		_, _ = integrationDB.Exec(`DELETE FROM account_groups WHERE group_id=$1`, group)
		_, _ = integrationDB.Exec(`DELETE FROM groups WHERE id=$1`, group)
		_, _ = integrationDB.Exec(`DELETE FROM channel_manager_commands WHERE account_id=$1`, id)
	})
	_, err = integrationDB.Exec(`INSERT INTO account_groups(account_id,group_id) VALUES($1,$2)`, id, group)
	require.NoError(t, err)
	read := func() service.ChannelControlAccount {
		list, e := readChannelControlAccounts(ctx, integrationDB, []int64{id}, false)
		require.NoError(t, e)
		require.Len(t, list, 1)
		return list[0]
	}
	owner := uuid.NewString()
	before := read()
	in := service.ChannelControlCommand{OperationID: uuid.NewString(), Owner: owner, AccountID: id, ExpectedRevision: before.Revision, Action: "bind", Mode: "auto"}
	bound, err := r.ChannelControlApply(ctx, in, 1)
	require.NoError(t, err)
	require.Equal(t, owner, bound.Owner)
	require.Greater(t, bound.Revision, before.Revision)
	replay, err := r.ChannelControlApply(ctx, in, 1)
	require.NoError(t, err)
	require.Equal(t, bound.Revision, replay.Revision)
	receipt, err := r.ChannelControlReceipt(ctx, in.OperationID, owner)
	require.NoError(t, err)
	require.Equal(t, bound.Revision, receipt.Revision)
	_, err = r.ChannelControlReceipt(ctx, in.OperationID, uuid.NewString())
	require.Error(t, err)
	var outboxCount int
	require.NoError(t, integrationDB.QueryRow(`SELECT count(*) FROM scheduler_outbox WHERE account_id=$1 AND payload->>'channel_manager'='true'`, id).Scan(&outboxCount))
	require.Equal(t, 1, outboxCount)
	hijack := in
	hijack.OperationID = uuid.NewString()
	hijack.Owner = uuid.NewString()
	hijack.ExpectedRevision = bound.Revision
	_, err = r.ChannelControlApply(ctx, hijack, 1)
	require.ErrorIs(t, err, service.ErrChannelControlConflict)
	lease := service.ChannelControlCommand{OperationID: uuid.NewString(), Owner: owner, AccountID: id, ExpectedRevision: bound.Revision, Action: "lease"}
	leased, err := r.ChannelControlApply(ctx, lease, 1)
	require.NoError(t, err)
	require.True(t, leased.LeaseUntil.After(time.Now()))
	require.Equal(t, bound.Revision, leased.Revision)
	_, err = integrationDB.Exec(`UPDATE accounts SET priority=70 WHERE id=$1`, id)
	require.NoError(t, err)
	_, err = r.ChannelControlApply(ctx, lease, 1)
	require.ErrorIs(t, err, service.ErrChannelControlConflict)
	require.Equal(t, 70, read().Priority)
	// Releasing an invalidated binding is always possible and never undoes the edit.
	release := lease
	release.OperationID = uuid.NewString()
	release.Action = "release"
	released, err := r.ChannelControlApply(ctx, release, 1)
	require.NoError(t, err)
	require.Empty(t, released.Owner)
	require.Equal(t, 70, released.Priority)
}

func TestChannelControlPostgresConcurrentChangeAndManualPause(t *testing.T) {
	ctx := context.Background()
	r := &accountRepository{sql: integrationDB}
	id := aiOpsIntegrationAccount(t)
	t.Cleanup(func() { _, _ = integrationDB.Exec(`DELETE FROM channel_manager_commands WHERE account_id=$1`, id) })
	list, err := readChannelControlAccounts(ctx, integrationDB, []int64{id}, false)
	require.NoError(t, err)
	owner := uuid.NewString()
	in := service.ChannelControlCommand{OperationID: uuid.NewString(), Owner: owner, AccountID: id, ExpectedRevision: list[0].Revision, Action: "bind", Mode: "manual"}
	bound, err := r.ChannelControlApply(ctx, in, 1)
	require.NoError(t, err)
	pause := false
	in.OperationID = uuid.NewString()
	in.ExpectedRevision = bound.Revision
	in.Action = "update"
	in.Mode = ""
	in.Schedulable = &pause
	stopped, err := r.ChannelControlApply(ctx, in, 1)
	require.NoError(t, err)
	require.False(t, stopped.Schedulable)
	old := in
	old.OperationID = uuid.NewString()
	_, err = r.ChannelControlApply(ctx, old, 1)
	require.ErrorIs(t, err, service.ErrChannelControlConflict)
	// Active competing controller blocks new claims and changes.
	_, err = integrationDB.Exec(`UPDATE accounts SET extra=extra||'{"auto_config_concurrency":{}}'::jsonb WHERE id=$1`, id)
	require.NoError(t, err)
	current, _ := readChannelControlAccounts(ctx, integrationDB, []int64{id}, false)
	in = service.ChannelControlCommand{OperationID: uuid.NewString(), Owner: owner, AccountID: id, ExpectedRevision: current[0].Revision, Action: "bind", Mode: "manual"}
	_, err = r.ChannelControlApply(ctx, in, 1)
	require.ErrorIs(t, err, service.ErrChannelControlConflict)
}

func TestChannelControlPostgresAdaptiveExecutionAndBudget(t *testing.T) {
	ctx := context.Background()
	r := &accountRepository{sql: integrationDB}
	a, b := aiOpsIntegrationAccount(t), aiOpsIntegrationAccount(t)
	var group int64
	require.NoError(t, integrationDB.QueryRow(`INSERT INTO groups(name,platform) VALUES($1,'openai') RETURNING id`, "adaptive-"+uuid.NewString()).Scan(&group))
	t.Cleanup(func() {
		_, _ = integrationDB.Exec(`DELETE FROM channel_manager_commands WHERE account_id=$1`, a)
		_, _ = integrationDB.Exec(`DELETE FROM account_groups WHERE group_id=$1`, group)
		_, _ = integrationDB.Exec(`DELETE FROM groups WHERE id=$1`, group)
	})
	for _, id := range []int64{a, b} {
		_, err := integrationDB.Exec(`UPDATE accounts SET type='apikey',priority=50,credentials=jsonb_build_object('base_url',$2::text) WHERE id=$1`, id, fmt.Sprintf("https://fixture-%d.invalid", id))
		require.NoError(t, err)
		_, err = integrationDB.Exec(`INSERT INTO account_groups(account_id,group_id) VALUES($1,$2)`, id, group)
		require.NoError(t, err)
	}
	rows, err := readChannelControlAccounts(ctx, integrationDB, []int64{a}, false)
	require.NoError(t, err)
	owner := uuid.NewString()
	bind := service.ChannelControlCommand{OperationID: uuid.NewString(), Owner: owner, AccountID: a, ExpectedRevision: rows[0].Revision, Action: "bind", Mode: "auto"}
	state, err := r.ChannelControlApply(ctx, bind, 1)
	require.NoError(t, err)
	lease := service.ChannelControlCommand{OperationID: uuid.NewString(), Owner: owner, AccountID: a, ExpectedRevision: state.Revision, Action: "lease"}
	state, err = r.ChannelControlApply(ctx, lease, 1)
	require.NoError(t, err)
	now := time.Now()
	priority := 60
	in := service.ChannelControlCommand{OperationID: uuid.NewString(), Owner: owner, AccountID: a, ExpectedRevision: state.Revision, Action: "adaptive", Priority: &priority, ObservedAt: &now, EvidenceDigest: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", FallbackIDs: []int64{b}}
	state, err = r.ChannelControlApply(ctx, in, 1)
	require.NoError(t, err)
	require.Equal(t, 60, state.Priority)
	require.NotNil(t, state.LastAdjustedAt)
	replay, err := r.ChannelControlApply(ctx, in, 1)
	require.NoError(t, err)
	require.Equal(t, state.Revision, replay.Revision)
	in.OperationID = uuid.NewString()
	in.ExpectedRevision = state.Revision
	priority = 70
	_, err = r.ChannelControlApply(ctx, in, 1)
	require.ErrorIs(t, err, service.ErrChannelControlBlocked, "wait for nonoverlapping windows")
	_, err = integrationDB.Exec(`UPDATE channel_manager_controls SET last_adjusted_at=now()-interval '11 minutes' WHERE account_id=$1`, a)
	require.NoError(t, err)
	for n := 0; n < 11; n++ {
		_, err = integrationDB.Exec(`INSERT INTO channel_manager_commands(operation_id,owner,account_id,action,request_hash,result,actor_id) VALUES($1,$2,$3,'adaptive','synthetic','{}',1)`, uuid.NewString(), owner, a)
		require.NoError(t, err)
	}
	_, err = r.ChannelControlApply(ctx, in, 1)
	require.ErrorIs(t, err, service.ErrChannelControlBlocked, "rolling budget is enforced in main-site transaction")
}
