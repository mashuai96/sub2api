//go:build integration

package service_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAffiliateRefundPostgres(t *testing.T) {
	dsn := os.Getenv("LOTTERY_TEST_DSN")
	if dsn == "" {
		t.Skip("set LOTTERY_TEST_DSN to an isolated test database")
	}
	require.Contains(t, dsn, "sub2api_lottery_test")
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	db.SetMaxOpenConns(20)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	require.NoError(t, repository.ApplyMigrations(ctx, db))
	c := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))

	repo := repository.NewAffiliateRepository(c, db)
	affiliate := service.NewAffiliateService(repo, nil, nil, nil)
	codes := repository.NewRedeemCodeRepository(c)
	setup := func(t *testing.T) (lotteryFixture, int64) {
		t.Helper()
		f := newLotteryFixture(t, c, db)
		inviter := f.newInvitee(t).uid
		bound, err := repo.BindInviter(ctx, f.uid, inviter)
		require.NoError(t, err)
		require.True(t, bound)
		_, err = f.users.AdjustBalance(ctx, f.uid, 200)
		require.NoError(t, err)
		return f, inviter
	}
	quota := func(t *testing.T, inviter int64) float64 {
		t.Helper()
		summary, err := repo.EnsureUserAffiliate(ctx, inviter)
		require.NoError(t, err)
		return summary.AffQuota
	}

	// Production entrypoints defer only reversal during coexistence. Refund,
	// idempotency, balance, accrual and transfer behavior must remain real.
	balance := func(t *testing.T, uid int64) float64 {
		t.Helper()
		var amount float64
		require.NoError(t, db.QueryRowContext(ctx, "SELECT balance::double precision FROM users WHERE id=$1", uid).Scan(&amount))
		return amount
	}
	t.Run("manual refund remains idempotent while reversal is deferred", func(t *testing.T) {
		f, inviter := setup(t)
		before := balance(t, f.uid)
		_, err := repo.AccrueQuota(ctx, inviter, f.uid, 6, 200, 0, nil)
		require.NoError(t, err)
		admin := service.ProvideAdminService(nil, f.users, nil, nil, nil, nil, codes, nil, nil, nil, nil, nil, nil, c, nil, f.subs, repository.NewUserSubscriptionRepository(c), nil, nil, affiliate, nil, nil, nil, f.s, nil, nil)

		opCtx := service.WithAdminBalanceOperation(ctx, "admin:test", fmt.Sprintf("refund-%d", f.uid))
		for range 2 {
			_, err = admin.UpdateUserBalance(opCtx, f.uid, 50, "subtract", "")
			require.NoError(t, err)
		}
		require.InDelta(t, 6, quota(t, inviter), 1e-8)
		require.InDelta(t, before-50, balance(t, f.uid), 1e-8, "idempotent refund still deducts exactly once")

		_, err = admin.UpdateUserBalance(service.WithSkipAffiliateReversal(ctx), f.uid, 50, "subtract", "")
		require.NoError(t, err)
		require.InDelta(t, 6, quota(t, inviter), 1e-8)

		// 余额不足的退款整笔回滚，返利不动。
		_, err = admin.UpdateUserBalance(ctx, f.uid, 1000, "subtract", "")
		require.Error(t, err)
		require.InDelta(t, 6, quota(t, inviter), 1e-8)
		require.InDelta(t, before-100, balance(t, f.uid), 1e-8)
	})

	// The public reversal requests are deferred, but real thaw/transfer/accrual
	// concurrency still has to reconcile every positive quota and ledger row.
	t.Run("concurrent thaw transfer accrual with deferred reversals stay consistent", func(t *testing.T) {
		f, inviter := setup(t)
		const rounds = 10
		for range rounds {
			_, err := repo.AccrueQuota(ctx, inviter, f.uid, 3, 100, 1, nil)
			require.NoError(t, err)
		}
		_, err := db.ExecContext(ctx, "UPDATE user_affiliate_ledger SET frozen_until = NOW() - INTERVAL '1 second' WHERE user_id = $1", inviter)
		require.NoError(t, err)

		var wg sync.WaitGroup
		errs := make(chan error, rounds*4)
		run := func(fn func() error) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := fn(); err != nil && !errors.Is(err, service.ErrAffiliateQuotaEmpty) {
					errs <- err
				}
			}()
		}
		for range rounds {
			run(func() error { _, err := affiliate.ReverseInviteRebate(ctx, f.uid, 50); return err })
			run(func() error { _, err := repo.ThawFrozenQuota(ctx, inviter); return err })
			run(func() error { _, _, err := repo.TransferQuotaToBalance(ctx, inviter); return err })
			run(func() error { _, err := repo.AccrueQuota(ctx, inviter, f.uid, 3, 100, 0, nil); return err })
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			require.NoError(t, err)
		}

		var available, frozen, history, transferred, net float64
		require.NoError(t, db.QueryRowContext(ctx, "SELECT aff_quota, aff_frozen_quota, aff_history_quota FROM user_affiliates WHERE user_id = $1", inviter).Scan(&available, &frozen, &history))
		require.NoError(t, db.QueryRowContext(ctx, "SELECT COALESCE(SUM(amount) FILTER (WHERE action = 'transfer'), 0), COALESCE(SUM(amount) FILTER (WHERE action IN ('accrue', 'reverse')), 0) FROM user_affiliate_ledger WHERE user_id = $1", inviter).Scan(&transferred, &net))
		require.InDelta(t, 60, net, 1e-8) // 20 real accruals × 3; public reversal is deferred, not silently simulated.
		var reversedRows int
		require.NoError(t, db.QueryRowContext(ctx, "SELECT COUNT(*) FROM user_affiliate_ledger WHERE user_id=$1 AND action='reverse'", inviter).Scan(&reversedRows))
		require.Zero(t, reversedRows)
		require.InDelta(t, net, history, 1e-8)
		require.InDelta(t, 0, frozen, 1e-8)
		require.InDelta(t, net, available+transferred, 1e-8)
	})

	t.Run("order refund preserves balance deduction without reversal rows or false audits", func(t *testing.T) {
		f, inviter := setup(t)
		before := balance(t, f.uid)
		order, err := c.PaymentOrder.Create().SetUserID(f.uid).SetUserEmail("refund@test.invalid").SetUserName("Test").SetAmount(100).SetPayAmount(100).SetRechargeCode(fmt.Sprintf("aff-pay-%d", f.uid)).SetOutTradeNo(fmt.Sprintf("aff-order-%d", f.uid)).SetPaymentType("alipay").SetPaymentTradeNo("").SetStatus(service.OrderStatusCompleted).SetOrderType(payment.OrderTypeBalance).SetClientIP("127.0.0.1").SetSrcHost("localhost").SetExpiresAt(time.Now().Add(time.Hour)).Save(ctx)
		require.NoError(t, err)
		_, err = repo.AccrueQuota(ctx, inviter, f.uid, 3, 100, 0, &order.ID)
		require.NoError(t, err)
		_, err = repo.AccrueQuota(ctx, inviter, f.uid, 9, 300, 0, nil)
		require.NoError(t, err)

		redeem := service.ProvideRedeemService(codes, f.users, f.subs, nil, nil, c, nil, affiliate, f.s)
		payments := service.ProvidePaymentService(c, payment.NewRegistry(), nil, redeem, f.subs, nil, f.users, nil, affiliate, nil, f.s)
		result, err := payments.ExecuteRefund(ctx, &service.RefundPlan{OrderID: order.ID, Order: order, RefundAmount: 50, BalanceToDeduct: 50, DeductionType: payment.DeductionTypeBalance})
		require.NoError(t, err)
		require.True(t, result.Success)
		require.InDelta(t, 12, quota(t, inviter), 1e-8)
		require.InDelta(t, before-50, balance(t, f.uid), 1e-8)
		require.Equal(t, 50.0, result.BalanceDeducted)

		logs, err := payments.GetOrderAuditLogs(ctx, order.ID)
		require.NoError(t, err)
		var reversed int
		for _, log := range logs {
			require.NotEqual(t, "AFFILIATE_REBATE_REVERSE_FAILED", log.Action)
			if log.Action == "AFFILIATE_REBATE_REVERSED" {
				reversed++
			}
		}
		require.Zero(t, reversed, "deferred reversal must not emit a success audit")
		var reversedRows int
		require.NoError(t, db.QueryRowContext(ctx, "SELECT COUNT(*) FROM user_affiliate_ledger WHERE user_id=$1 AND action='reverse'", inviter).Scan(&reversedRows))
		require.Zero(t, reversedRows)
	})

	t.Run("published MS94 ledger-first thaw interleaves with real candidate thaw", func(t *testing.T) {
		f, inviter := setup(t)
		_, err := repo.AccrueQuota(ctx, inviter, f.uid, 3, 100, 1, nil)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, "UPDATE user_affiliate_ledger SET frozen_until=NOW()-INTERVAL '1 second' WHERE user_id=$1", inviter)
		require.NoError(t, err)
		bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		old, err := db.BeginTx(bounded, nil)
		require.NoError(t, err)
		defer func() { _ = old.Rollback() }()
		_, err = old.ExecContext(bounded, "SET LOCAL lock_timeout='750ms'")
		require.NoError(t, err)
		var oldPID int
		require.NoError(t, old.QueryRowContext(bounded, "SELECT pg_backend_pid()").Scan(&oldPID))
		var claimed float64
		// These are the exact two SQL statements from published MS.94's
		// thawFrozenQuotaTx. Real separate PostgreSQL transactions are used;
		// no claim is made that this replaces the coordinator's old-image test.
		require.NoError(t, old.QueryRowContext(bounded, ms94AffiliateThawLedgerSQL, inviter).Scan(&claimed))
		require.Equal(t, 3.0, claimed)
		type thawResult struct {
			amount float64
			err    error
		}
		finished := make(chan thawResult, 1)
		go func() {
			amount, err := repo.ThawFrozenQuota(bounded, inviter)
			finished <- thawResult{amount, err}
		}()
		received := false
		defer func() {
			cancel()
			_ = old.Rollback()
			if !received {
				select {
				case <-finished:
				case <-time.After(2 * time.Second):
					t.Error("candidate thaw did not stop")
				}
			}
		}()
		require.Eventually(t, func() bool {
			var waiting bool
			err := db.QueryRowContext(bounded, "SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid)))", oldPID).Scan(&waiting)
			return err == nil && waiting
		}, 3*time.Second, 10*time.Millisecond, "candidate must reach the locked ledger row")
		// A profile-first candidate would now hold this profile while waiting
		// for our ledger lock, making this UPDATE time out (or deadlock).
		_, err = old.ExecContext(bounded, ms94AffiliateThawProfileSQL, claimed, inviter)
		require.NoError(t, err, "old writer must acquire profile after ledger without an inverted-order cycle")
		require.NoError(t, old.Commit())
		select {
		case outcome := <-finished:
			received = true
			require.NoError(t, outcome.err)
			require.Zero(t, outcome.amount, "candidate must not thaw the old writer's committed charge twice")
		case <-bounded.Done():
			t.Fatal(bounded.Err())
		}
		summary, err := repo.EnsureUserAffiliate(ctx, inviter)
		require.NoError(t, err)
		require.Equal(t, 3.0, summary.AffQuota)
		require.Zero(t, summary.AffFrozenQuota)
		require.Equal(t, 3.0, summary.AffHistoryQuota)
	})
}

const ms94AffiliateThawLedgerSQL = `
WITH matured AS (
    UPDATE user_affiliate_ledger
    SET frozen_until = NULL, updated_at = NOW()
    WHERE user_id = $1
      AND frozen_until IS NOT NULL
      AND frozen_until <= NOW()
    RETURNING amount
)
SELECT COALESCE(SUM(amount), 0) FROM matured`

const ms94AffiliateThawProfileSQL = `
UPDATE user_affiliates
SET aff_quota = aff_quota + $1,
    aff_frozen_quota = GREATEST(aff_frozen_quota - $1, 0),
    updated_at = NOW()
WHERE user_id = $2`
