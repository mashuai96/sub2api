package repository

import (
	"context"
	"testing"
	"testing/fstest"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

func TestCheckMigrationsRiyueRetainedHistory(t *testing.T) {
	for name, checksum := range retainedRiyueMigrationHistory {
		t.Run(name, func(t *testing.T) {
			for _, mode := range []string{"exact", "changed history", "embedded mismatch"} {
				t.Run(mode, func(t *testing.T) {
					db, mock, err := sqlmock.New()
					require.NoError(t, err)
					defer db.Close()
					expectReadOnlyMigrationCheck(mock)
					recorded := checksum
					if mode == "changed history" {
						recorded = "unreviewed"
					}
					mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").WillReturnRows(sqlmock.NewRows([]string{"filename", "checksum"}).AddRow(name, recorded))
					mock.ExpectRollback()
					files := fstest.MapFS{}
					if mode == "embedded mismatch" {
						files[name] = &fstest.MapFile{Data: []byte("SELECT 1;")}
					}
					err = checkMigrationsFS(context.Background(), db, files)
					switch mode {
					case "exact":
						require.NoError(t, err)
					case "changed history":
						require.ErrorContains(t, err, "unknown applied migration")
					default:
						require.ErrorContains(t, err, "checksum mismatch")
					}
					require.NoError(t, mock.ExpectationsWereMet())
				})
			}
		})
	}
}

func TestCheckMigrationsRiyueDeferredCleanup(t *testing.T) {
	for _, name := range []string{"398_drop_user_traffic.sql", "399_remove_oauth_429_model_blocks.sql", "400_drop_request_diagnostics.sql", "455_subsite_default_group_authorization.sql"} {
		t.Run(name, func(t *testing.T) {
			data, err := migrations.FS.ReadFile(name)
			require.NoError(t, err)
			for _, applied := range []bool{false, true} {
				db, mock, err := sqlmock.New()
				require.NoError(t, err)
				defer db.Close()
				expectReadOnlyMigrationCheck(mock)
				rows := sqlmock.NewRows([]string{"filename", "checksum"})
				if applied {
					rows.AddRow(name, "wrong")
				}
				mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").WillReturnRows(rows)
				mock.ExpectRollback()
				err = checkMigrationsFS(context.Background(), db, fstest.MapFS{name: &fstest.MapFile{Data: data}})
				if applied {
					require.ErrorContains(t, err, "checksum mismatch")
				} else {
					require.NoError(t, err)
				}
				require.NoError(t, mock.ExpectationsWereMet())
			}
		})
	}
}
