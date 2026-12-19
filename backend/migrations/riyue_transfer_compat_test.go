//go:build integration

package migrations

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// An explicit fixture DSN keeps this test independent of production and Docker.
func TestRiyueTransferMigrationCompatibility(t *testing.T) {
	dsn := os.Getenv("SUB2API_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires an isolated PostgreSQL fixture")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	reservation, err := FS.ReadFile("429_team_deposit_reservations.sql")
	require.NoError(t, err)
	review, err := FS.ReadFile("432_personal_transfer_review.sql")
	require.NoError(t, err)
	for _, scenario := range []string{"fresh", "compatible preview", "conflicting guard", "unvalidated guard", "conflicting correlation"} {
		t.Run(scenario, func(t *testing.T) {
			tx, err := db.BeginTx(ctx, nil)
			require.NoError(t, err)
			defer tx.Rollback()
			exec := func(query string) {
				_, err := tx.ExecContext(ctx, query)
				require.NoError(t, err)
			}
			exec(`CREATE SCHEMA riyue_transfer_fixture; SET LOCAL search_path TO riyue_transfer_fixture;
CREATE TABLE users (id BIGINT PRIMARY KEY); INSERT INTO users VALUES (1);
CREATE TABLE personal_transfer_leases (id TEXT PRIMARY KEY, user_id BIGINT NOT NULL REFERENCES users(id), created_at TIMESTAMPTZ NOT NULL DEFAULT now());
INSERT INTO personal_transfer_leases(id,user_id) VALUES ('existing',1);`)
			var before int64
			if scenario != "fresh" {
				exec(`ALTER TABLE personal_transfer_leases
ADD COLUMN funding_state TEXT NOT NULL DEFAULT 'legacy' CHECK (funding_state IN ('legacy','active','bounded','review')),
ADD COLUMN reserved_amount NUMERIC(20,8) CHECK (reserved_amount >= 0 AND reserved_amount < 'Infinity'::numeric),
ADD CONSTRAINT personal_transfer_bound CHECK ((funding_state = 'bounded') = (reserved_amount IS NOT NULL)),
ADD COLUMN origin_api_key_id BIGINT, ADD COLUMN origin_client_request_id UUID, ADD COLUMN origin_turn INTEGER;
UPDATE personal_transfer_leases SET funding_state='bounded',reserved_amount=12.5,origin_api_key_id=99,origin_client_request_id='00000000-0000-0000-0000-000000000001',origin_turn=3;`)
				require.NoError(t, tx.QueryRowContext(ctx, `SELECT oid::bigint FROM pg_constraint WHERE conrelid='personal_transfer_leases'::regclass AND conname='personal_transfer_bound'`).Scan(&before))
			}
			if scenario == "conflicting guard" {
				exec(`ALTER TABLE personal_transfer_leases DROP CONSTRAINT personal_transfer_bound, ADD CONSTRAINT personal_transfer_bound CHECK (true)`)
			}
			if scenario == "unvalidated guard" {
				exec(`ALTER TABLE personal_transfer_leases DROP CONSTRAINT personal_transfer_bound, ADD CONSTRAINT personal_transfer_bound CHECK ((funding_state = 'bounded') = (reserved_amount IS NOT NULL)) NOT VALID`)
			}
			_, err = tx.ExecContext(ctx, string(reservation))
			if scenario == "conflicting guard" || scenario == "unvalidated guard" {
				require.ErrorContains(t, err, "Incompatible personal transfer constraint")
				return
			}
			require.NoError(t, err)
			if scenario == "conflicting correlation" {
				exec(`ALTER TABLE personal_transfer_leases ALTER COLUMN origin_turn TYPE TEXT`)
			}
			_, err = tx.ExecContext(ctx, string(review))
			if scenario == "conflicting correlation" {
				require.ErrorContains(t, err, "Incompatible personal transfer correlation column")
				return
			}
			require.NoError(t, err)
			if scenario == "compatible preview" {
				var after int64
				require.NoError(t, tx.QueryRowContext(ctx, `SELECT oid::bigint FROM pg_constraint WHERE conrelid='personal_transfer_leases'::regclass AND conname='personal_transfer_bound'`).Scan(&after))
				require.Equal(t, before, after)
				var preserved bool
				require.NoError(t, tx.QueryRowContext(ctx, `SELECT funding_state='bounded' AND reserved_amount=12.5 AND origin_api_key_id=99 AND origin_turn=3 AND origin_client_request_id='00000000-0000-0000-0000-000000000001' FROM personal_transfer_leases WHERE id='existing'`).Scan(&preserved))
				require.True(t, preserved)
			}
			for _, amount := range []string{"NULL", "-1", "'Infinity'", "'NaN'"} {
				exec("SAVEPOINT invalid_reservation")
				_, err = tx.ExecContext(ctx, `UPDATE personal_transfer_leases SET funding_state='bounded',reserved_amount=`+amount+` WHERE id='existing'`)
				require.Error(t, err)
				exec("ROLLBACK TO SAVEPOINT invalid_reservation")
			}
			var count int
			require.NoError(t, tx.QueryRowContext(ctx, "SELECT count(*) FROM personal_transfer_leases").Scan(&count))
			require.Equal(t, 1, count)
		})
	}
}
