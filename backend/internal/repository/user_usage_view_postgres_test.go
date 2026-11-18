//go:build video_integration

package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func usageViewPostgresDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("VIDEO_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("isolated PostgreSQL required")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	var name string
	require.NoError(t, db.QueryRow("SELECT current_database()").Scan(&name))
	require.True(t, strings.HasPrefix(name, "sub_ms_video_test_"))
	require.NoError(t, ApplyMigrations(context.Background(), db))
	return db
}

func TestUserUsageViewPostgres(t *testing.T) {
	db := usageViewPostgresDB(t)
	ctx := context.Background()
	ids := make([]int64, 2)
	for i, email := range []string{"usage-view-a@fixture.invalid", "usage-view-b@fixture.invalid"} {
		require.NoError(t, db.QueryRow(`INSERT INTO users(email,password_hash,balance) VALUES($1,'fixture',12.34) RETURNING id`, email).Scan(&ids[i]))
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id IN ($1,$2)`, ids[0], ids[1]) })
	repo := &userRepository{sql: db}
	mode, err := repo.GetUsageView(ctx, ids[0])
	require.NoError(t, err)
	require.Equal(t, service.UsageViewDefault, mode)
	require.NoError(t, repo.SetUsageView(ctx, ids[0], service.UsageViewLatest))
	reloaded := &userRepository{sql: db}
	mode, err = reloaded.GetUsageView(ctx, ids[0])
	require.NoError(t, err)
	require.Equal(t, service.UsageViewLatest, mode)
	mode, err = repo.GetUsageView(ctx, ids[1])
	require.NoError(t, err)
	require.Equal(t, service.UsageViewDefault, mode)
	var balance string
	require.NoError(t, db.QueryRow(`SELECT balance::text FROM users WHERE id=$1`, ids[0]).Scan(&balance))
	require.Equal(t, "12.34000000", balance)
	require.Error(t, repo.SetUsageView(ctx, ids[0], "invalid"))
	require.NoError(t, repo.SetUsageView(ctx, ids[0], service.UsageViewLegacy))
	_, err = db.Exec(`UPDATE users SET deleted_at=NOW() WHERE id=$1`, ids[0])
	require.NoError(t, err)
	_, err = repo.GetUsageView(ctx, ids[0])
	require.ErrorIs(t, err, service.ErrUserNotFound)
	require.ErrorIs(t, repo.SetUsageView(ctx, ids[0], service.UsageViewLatest), service.ErrUserNotFound)
	require.ErrorIs(t, repo.SetUsageView(ctx, -1, service.UsageViewLatest), service.ErrUserNotFound)
}

type usageViewFailingRedeems struct{ service.RedeemCodeRepository }

func (*usageViewFailingRedeems) Create(context.Context, *service.RedeemCode) error {
	return errors.New("fixture observer ledger failure")
}

func TestUserUsageViewPostgresAdminUpdates(t *testing.T) {
	db := usageViewPostgresDB(t)
	ctx := context.Background()
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	repo := newUserRepositoryWithSQL(client, db)
	admin := func(codes service.RedeemCodeRepository) service.AdminService {
		if codes == nil {
			codes = NewRedeemCodeRepository(client)
		}
		return service.NewAdminService(nil, repo, NewAdminGroupRepository(client, db), nil, nil, nil,
			codes, nil, nil, nil, nil, nil, nil, client, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	}
	svc := admin(nil)
	newUser := func(t *testing.T) *service.User {
		t.Helper()
		u := &service.User{Email: fmt.Sprintf("usage-admin-%d@fixture.invalid", time.Now().UnixNano()),
			Username: "before", PasswordHash: "fixture", Role: service.RoleUser, Status: service.StatusActive,
			Balance: 12.34, Concurrency: 5, RPMLimit: 3}
		require.NoError(t, repo.Create(ctx, u))
		t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id=$1`, u.ID) })
		return u
	}
	assertMode := func(t *testing.T, id int64, want string) {
		t.Helper()
		// A fresh service/repository represents the viewer's GET after saving.
		viewer := service.NewUserService(newUserRepositoryWithSQL(client, db), nil, nil, nil)
		mode, err := viewer.GetUsageView(ctx, id)
		require.NoError(t, err)
		require.Equal(t, want, mode.EffectiveMode)
	}
	latest, legacy := service.UsageViewLatest, service.UsageViewLegacy

	t.Run("commit_omission_and_user_isolation", func(t *testing.T) {
		u, other := newUser(t), newUser(t)
		assertMode(t, u.ID, legacy)
		var count int
		require.NoError(t, db.QueryRow(`SELECT count(*) FROM user_usage_preferences WHERE user_id=$1`, u.ID).Scan(&count))
		require.Zero(t, count, "reading the classic default must not insert a preference")
		name, notes := "after", "edited together"
		updated, err := svc.UpdateUser(ctx, u.ID, &service.UpdateUserInput{Username: &name, Notes: &notes, UsageView: &latest})
		require.NoError(t, err)
		require.Equal(t, name, updated.Username)
		stored, err := repo.GetByID(ctx, u.ID)
		require.NoError(t, err)
		require.Equal(t, name, stored.Username)
		require.Equal(t, notes, stored.Notes)
		require.Equal(t, u.Balance, stored.Balance)
		require.Equal(t, u.Concurrency, stored.Concurrency)
		require.Equal(t, u.RPMLimit, stored.RPMLimit)
		assertMode(t, u.ID, latest)
		assertMode(t, other.ID, legacy)
		otherStored, err := repo.GetByID(ctx, other.ID)
		require.NoError(t, err)
		require.Equal(t, other.Username, otherStored.Username)
		require.Equal(t, other.Balance, otherStored.Balance)
		notes = "preference omitted"
		_, err = svc.UpdateUser(ctx, u.ID, &service.UpdateUserInput{Notes: &notes})
		require.NoError(t, err)
		assertMode(t, u.ID, latest)
		_, err = svc.UpdateUser(ctx, other.ID, &service.UpdateUserInput{Notes: &notes})
		require.NoError(t, err)
		require.NoError(t, db.QueryRow(`SELECT count(*) FROM user_usage_preferences WHERE user_id=$1`, other.ID).Scan(&count))
		require.Zero(t, count, "omission must preserve an implicit default")
		_, err = svc.UpdateUser(ctx, u.ID, &service.UpdateUserInput{UsageView: &legacy})
		require.NoError(t, err)
		assertMode(t, u.ID, legacy)
	})

	t.Run("preference_failure_rolls_back_user_groups_and_identity", func(t *testing.T) {
		u := newUser(t)
		require.NoError(t, repo.SetUsageView(ctx, u.ID, legacy))
		_, err := db.Exec(fmt.Sprintf(`ALTER TABLE user_usage_preferences ADD CONSTRAINT usage_view_fixture_failure CHECK (user_id <> %d OR view_mode <> 'latest')`, u.ID))
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = db.Exec(`ALTER TABLE user_usage_preferences DROP CONSTRAINT usage_view_fixture_failure`)
		})
		group, err := client.Group.Create().SetName("usage view rollback fixture").SetPlatform(service.PlatformOpenAI).Save(ctx)
		require.NoError(t, err)
		t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM groups WHERE id=$1`, group.ID) })
		name, email, groups := "must roll back", "new-"+u.Email, []int64{group.ID}
		updated, err := svc.UpdateUser(ctx, u.ID, &service.UpdateUserInput{
			Username: &name, Email: email, AllowedGroups: &groups, UsageView: &latest,
		})
		require.Nil(t, updated)
		require.ErrorContains(t, err, "usage_view_fixture_failure")
		stored, err := repo.GetByID(ctx, u.ID)
		require.NoError(t, err)
		require.Equal(t, u.Username, stored.Username)
		require.Equal(t, u.Email, stored.Email)
		require.Empty(t, stored.AllowedGroups)
		assertMode(t, u.ID, legacy)
		var subject string
		require.NoError(t, db.QueryRow(`SELECT provider_subject FROM auth_identities WHERE user_id=$1 AND provider_type='email'`, u.ID).Scan(&subject))
		require.Equal(t, u.Email, subject)
	})

	t.Run("user_failure_and_invalid_mode_preserve_preference", func(t *testing.T) {
		u, other := newUser(t), newUser(t)
		require.NoError(t, repo.SetUsageView(ctx, u.ID, latest))
		name := "must not persist"
		_, err := svc.UpdateUser(ctx, u.ID, &service.UpdateUserInput{Username: &name, Email: other.Email, UsageView: &legacy})
		require.ErrorIs(t, err, service.ErrEmailExists)
		assertMode(t, u.ID, latest)
		invalid := "unsupported"
		_, err = svc.UpdateUser(ctx, u.ID, &service.UpdateUserInput{Username: &name, UsageView: &invalid,
			Role: service.RoleObserver, ObserverSetup: &service.ObserverSetupOptions{GrantResources: true}})
		require.Equal(t, "INVALID_USAGE_VIEW", infraerrors.Reason(err))
		stored, err := repo.GetByID(ctx, u.ID)
		require.NoError(t, err)
		require.Equal(t, u.Username, stored.Username)
		require.Equal(t, u.Email, stored.Email)
		require.Equal(t, u.Role, stored.Role)
		require.Equal(t, u.Balance, stored.Balance)
		assertMode(t, u.ID, latest)
	})

	t.Run("transaction_reads_are_isolated_until_commit", func(t *testing.T) {
		u := newUser(t)
		for _, commit := range []bool{false, true} {
			tx, err := client.Tx(ctx)
			require.NoError(t, err)
			t.Cleanup(func() { _ = tx.Rollback() })
			txCtx := dbent.NewTxContext(ctx, tx)
			changed := *u
			changed.Username = "transaction edit"
			require.NoError(t, repo.Update(txCtx, &changed, service.UserUpdateFields{Username: true}))
			require.NoError(t, repo.SetUsageView(txCtx, u.ID, latest))
			mode, err := repo.GetUsageView(txCtx, u.ID)
			require.NoError(t, err)
			require.Equal(t, latest, mode)
			assertMode(t, u.ID, legacy)
			stored, err := repo.GetByID(ctx, u.ID)
			require.NoError(t, err)
			require.Equal(t, u.Username, stored.Username)
			if commit {
				require.NoError(t, tx.Commit())
				assertMode(t, u.ID, latest)
				stored, err = repo.GetByID(ctx, u.ID)
				require.NoError(t, err)
				require.Equal(t, changed.Username, stored.Username)
			} else {
				require.NoError(t, tx.Rollback())
				assertMode(t, u.ID, legacy)
			}
		}
	})

	t.Run("observer_setup_uses_same_transaction", func(t *testing.T) {
		u := newUser(t)
		input := &service.UpdateUserInput{Role: service.RoleObserver, UsageView: &latest,
			ObserverSetup: &service.ObserverSetupOptions{GrantResources: true}}
		_, err := admin(&usageViewFailingRedeems{}).UpdateUser(ctx, u.ID, input)
		require.ErrorContains(t, err, "fixture observer ledger failure")
		stored, err := repo.GetByID(ctx, u.ID)
		require.NoError(t, err)
		require.Equal(t, u.Role, stored.Role)
		require.Equal(t, u.Balance, stored.Balance)
		require.Equal(t, u.Concurrency, stored.Concurrency)
		assertMode(t, u.ID, legacy)
		_, err = svc.UpdateUser(ctx, u.ID, input)
		require.NoError(t, err)
		stored, err = repo.GetByID(ctx, u.ID)
		require.NoError(t, err)
		require.Equal(t, service.RoleObserver, stored.Role)
		require.InDelta(t, u.Balance+99999, stored.Balance, 1e-8)
		require.Equal(t, u.Concurrency+1000, stored.Concurrency)
		assertMode(t, u.ID, latest)
	})

	t.Run("missing_and_deleted_targets", func(t *testing.T) {
		_, err := svc.UpdateUser(ctx, -1, &service.UpdateUserInput{UsageView: &latest})
		require.ErrorIs(t, err, service.ErrUserNotFound)
		u := newUser(t)
		_, err = db.Exec(`UPDATE users SET deleted_at=NOW() WHERE id=$1`, u.ID)
		require.NoError(t, err)
		_, err = svc.UpdateUser(ctx, u.ID, &service.UpdateUserInput{UsageView: &latest})
		require.ErrorIs(t, err, service.ErrUserNotFound)
	})
}

func TestUserUsageViewPostgresGlobalDefault(t *testing.T) {
	db := usageViewPostgresDB(t)
	ctx := context.Background()
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	repo := newUserRepositoryWithSQL(client, db)
	settingsRepo := NewSettingRepository(client)
	settings := service.NewSettingService(settingsRepo, &config.Config{})
	viewer := service.NewUserService(repo, settingsRepo, nil, nil)
	admin := service.NewAdminService(nil, repo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, client, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	t.Cleanup(func() { _ = settingsRepo.Delete(ctx, service.SettingKeyUsageViewDefault) })
	ids := make([]int64, 3)
	for i := range ids {
		u := &service.User{Email: fmt.Sprintf("usage-global-%d-%d@fixture.invalid", time.Now().UnixNano(), i),
			Username: "before", PasswordHash: "fixture", Role: service.RoleUser, Status: service.StatusActive, Balance: 12.34}
		require.NoError(t, repo.Create(ctx, u))
		ids[i] = u.ID
		t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id=$1`, u.ID) })
	}
	legacy, latest, inherit := service.UsageViewLegacy, service.UsageViewLatest, service.UsageViewDefault
	require.NoError(t, repo.SetUsageView(ctx, ids[1], legacy))
	require.NoError(t, repo.SetUsageView(ctx, ids[2], latest))
	assertView := func(t *testing.T, id int64, mode, effective, global string) {
		t.Helper()
		view, err := viewer.GetUsageView(ctx, id)
		require.NoError(t, err)
		require.Equal(t, &service.UserUsageView{Mode: mode, EffectiveMode: effective, DefaultMode: global}, view)
	}
	setGlobal := func(t *testing.T, mode string) {
		t.Helper()
		before, err := settings.GetAllSettings(ctx)
		require.NoError(t, err)
		before.UsageViewDefault = mode
		require.NoError(t, settings.UpdateSettings(ctx, before))
	}

	t.Run("global_changes_preserve_explicit_rows", func(t *testing.T) {
		assertView(t, ids[0], inherit, legacy, legacy)
		assertView(t, ids[1], legacy, legacy, legacy)
		assertView(t, ids[2], latest, latest, legacy)
		var before, after string
		require.NoError(t, db.QueryRow(`SELECT json_agg(p ORDER BY user_id)::text FROM user_usage_preferences p WHERE user_id IN ($1,$2,$3)`, ids[0], ids[1], ids[2]).Scan(&before))
		for _, global := range []string{latest, legacy, latest} {
			setGlobal(t, global)
			assertView(t, ids[0], inherit, global, global)
			assertView(t, ids[1], legacy, legacy, global)
			assertView(t, ids[2], latest, latest, global)
		}
		require.NoError(t, ApplyMigrations(ctx, db))
		require.NoError(t, db.QueryRow(`SELECT json_agg(p ORDER BY user_id)::text FROM user_usage_preferences p WHERE user_id IN ($1,$2,$3)`, ids[0], ids[1], ids[2]).Scan(&after))
		require.Equal(t, before, after, "global changes and migrations must not rewrite any explicit override")
	})

	t.Run("admin_default_deletes_override_atomically_and_is_idempotent", func(t *testing.T) {
		setGlobal(t, latest)
		name := "inherits"
		for i := 0; i < 2; i++ {
			_, err := admin.UpdateUser(ctx, ids[1], &service.UpdateUserInput{Username: &name, UsageView: &inherit})
			require.NoError(t, err)
		}
		stored, err := repo.GetByID(ctx, ids[1])
		require.NoError(t, err)
		require.Equal(t, name, stored.Username)
		require.Equal(t, 12.34, stored.Balance)
		var count int
		require.NoError(t, db.QueryRow(`SELECT count(*) FROM user_usage_preferences WHERE user_id=$1`, ids[1]).Scan(&count))
		require.Zero(t, count)
		assertView(t, ids[1], inherit, latest, latest)
		setGlobal(t, legacy)
		assertView(t, ids[1], inherit, legacy, legacy)
		assertView(t, ids[2], latest, latest, legacy)
	})

	t.Run("delete_failure_rolls_back_admin_profile_edit", func(t *testing.T) {
		_, err := db.Exec(`CREATE FUNCTION usage_view_reject_delete() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'fixture delete failure'; END $$`)
		require.NoError(t, err)
		_, err = db.Exec(`CREATE TRIGGER usage_view_reject_delete BEFORE DELETE ON user_usage_preferences FOR EACH ROW EXECUTE FUNCTION usage_view_reject_delete()`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = db.Exec(`DROP TRIGGER usage_view_reject_delete ON user_usage_preferences`)
			_, _ = db.Exec(`DROP FUNCTION usage_view_reject_delete()`)
		})
		name := "must not persist"
		_, err = admin.UpdateUser(ctx, ids[2], &service.UpdateUserInput{Username: &name, UsageView: &inherit})
		require.ErrorContains(t, err, "fixture delete failure")
		stored, err := repo.GetByID(ctx, ids[2])
		require.NoError(t, err)
		require.Equal(t, "before", stored.Username)
		assertView(t, ids[2], latest, latest, legacy)
	})

	t.Run("user_update_failure_preserves_override", func(t *testing.T) {
		other, err := repo.GetByID(ctx, ids[0])
		require.NoError(t, err)
		_, err = admin.UpdateUser(ctx, ids[2], &service.UpdateUserInput{Email: other.Email, UsageView: &inherit})
		require.ErrorIs(t, err, service.ErrEmailExists)
		assertView(t, ids[2], latest, latest, legacy)
	})

	t.Run("delete_is_isolated_and_rollback_restores_override", func(t *testing.T) {
		tx, err := client.Tx(ctx)
		require.NoError(t, err)
		defer tx.Rollback()
		txCtx := dbent.NewTxContext(ctx, tx)
		require.NoError(t, repo.SetUsageView(txCtx, ids[2], inherit))
		mode, err := repo.GetUsageView(txCtx, ids[2])
		require.NoError(t, err)
		require.Equal(t, inherit, mode)
		assertView(t, ids[2], latest, latest, legacy)
		require.NoError(t, tx.Rollback())
		assertView(t, ids[2], latest, latest, legacy)
	})

	t.Run("default_rejects_missing_and_deleted_users", func(t *testing.T) {
		require.ErrorIs(t, repo.SetUsageView(ctx, -1, inherit), service.ErrUserNotFound)
		_, err := db.Exec(`UPDATE users SET deleted_at=NOW() WHERE id=$1`, ids[2])
		require.NoError(t, err)
		_, err = admin.UpdateUser(ctx, ids[2], &service.UpdateUserInput{UsageView: &inherit})
		require.ErrorIs(t, err, service.ErrUserNotFound)
		require.ErrorIs(t, repo.SetUsageView(ctx, ids[2], inherit), service.ErrUserNotFound)
		var saved string
		require.NoError(t, db.QueryRow(`SELECT view_mode FROM user_usage_preferences WHERE user_id=$1`, ids[2]).Scan(&saved))
		require.Equal(t, latest, saved)
	})
}
