package repository

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestRollingPeerCleanupDefersOnlyUnappliedDestructiveMigrations(t *testing.T) {
	for _, name := range []string{"398_drop_user_traffic.sql", "399_remove_oauth_429_model_blocks.sql", "400_drop_request_diagnostics.sql"} {
		t.Run(name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			prepareMigrationsBootstrapExpectations(mock)
			mock.ExpectQuery("SELECT checksum FROM schema_migrations WHERE filename = \\$1").
				WithArgs(name).WillReturnRows(sqlmock.NewRows([]string{"checksum"}))
			mock.ExpectExec("SELECT pg_advisory_unlock\\(\\$1\\)").
				WithArgs(migrationsAdvisoryLockID).WillReturnResult(sqlmock.NewResult(0, 1))
			err = applyMigrationsFS(context.Background(), db, fstest.MapFS{
				name: &fstest.MapFile{Data: []byte("DROP TABLE protected_peer_table;")},
			})
			require.NoError(t, err)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
	require.False(t, deferRollingPeerCleanup("400_quality_429_rounds.sql"))
	require.False(t, deferRollingPeerCleanup("unknown.sql"))
}

func TestRollingPeerCleanupStillRejectsAppliedChecksumMismatch(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	prepareMigrationsBootstrapExpectations(mock)
	const name = "398_drop_user_traffic.sql"
	mock.ExpectQuery("SELECT checksum FROM schema_migrations WHERE filename = \\$1").
		WithArgs(name).WillReturnRows(sqlmock.NewRows([]string{"checksum"}).AddRow("changed"))
	mock.ExpectExec("SELECT pg_advisory_unlock\\(\\$1\\)").
		WithArgs(migrationsAdvisoryLockID).WillReturnResult(sqlmock.NewResult(0, 1))
	err = applyMigrationsFS(context.Background(), db, fstest.MapFS{
		name: &fstest.MapFile{Data: []byte("DROP TABLE protected_peer_table;")},
	})
	require.ErrorContains(t, err, "checksum mismatch")
	require.NoError(t, mock.ExpectationsWereMet())
}
