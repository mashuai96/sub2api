package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestPresendAuthFenceRequiresCompleteSingleRow(t *testing.T) {
	for _, mode := range []string{"complete", "truncated", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			rows := sqlmock.NewRows([]string{"managed", "connection"}).AddRow(true, `{"id":"grant","account_id":7,"status":"active","revision":1,"capabilities":["responses"]}`)
			if mode != "complete" {
				rows.AddRow(true, `null`)
				if mode == "truncated" {
					rows.RowError(1, errors.New("result stream lost"))
				}
			}
			mock.ExpectQuery(`SELECT EXISTS`).WithArgs(int64(7), "grant").WillReturnRows(rows).RowsWillBeClosed()
			managed, grant, err := (&openAIOAuthReauthRepository{db: db}).ReadAuthConnectionFence(context.Background(), 7, "grant")
			if mode == "complete" {
				require.NoError(t, err)
				require.True(t, managed)
				require.Equal(t, "grant", grant.ID)
			} else {
				require.Error(t, err)
				require.False(t, managed)
				require.Nil(t, grant)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
