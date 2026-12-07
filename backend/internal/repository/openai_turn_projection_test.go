package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestOpenAITurnAdmissionSingleStatementProjection(t *testing.T) {
	for _, scenario := range []string{"plain", "shadow", "paused", "missing", "read_error", "bad_json", "rows_error"} {
		t.Run(scenario, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			repo := &accountRepository{sql: db}
			q := mock.ExpectQuery(regexp.QuoteMeta(openAITurnAdmissionSQL)).WithArgs(int64(7), false, nil)
			rows := sqlmock.NewRows([]string{"account", "proxy", "groups", "paused", "managed"})
			account := `{"id":7,"platform":"openai","type":"oauth","status":"active","schedulable":true,"credentials":{"access_token":"synthetic"},"parent_account_id":8,"quota_dimension":"spark"}`
			if scenario != "shadow" {
				account = `{"id":7,"platform":"openai","type":"apikey","status":"active","schedulable":true,"credentials":{"api_key":"synthetic"}}`
			}
			if scenario == "bad_json" {
				account = `{`
			}
			if scenario != "missing" {
				rows.AddRow(account, nil, `[{"account_id":7,"group_id":9,"allowed_models":["gpt-test"],"priority":1}]`, scenario == "paused", true)
			}
			if scenario == "shadow" {
				rows.AddRow(`{"id":8,"platform":"openai","type":"oauth","status":"active","schedulable":true}`, `{"id":2,"protocol":"http","host":"proxy.invalid","port":80}`, `[]`, false, false)
			}
			if scenario == "read_error" {
				q.WillReturnError(errors.New("read unavailable"))
			} else {
				if scenario == "rows_error" {
					rows.RowError(0, errors.New("partial read"))
				}
				q.WillReturnRows(rows)
			}
			collector := requesttiming.New(time.Now(), 0)
			ctx := requesttiming.With(context.Background(), collector)
			value, err := repo.GetOpenAITurnAdmissionSnapshot(ctx, 7)
			if scenario == "missing" || scenario == "read_error" || scenario == "bad_json" || scenario == "rows_error" {
				require.Error(t, err)
				require.Nil(t, value)
			} else {
				require.NoError(t, err)
				require.True(t, value.IndependentControlsRead)
				require.True(t, *value.AuthConnectionsManaged)
				require.Equal(t, []int64{9}, value.Account.GroupIDs)
				require.Equal(t, scenario == "paused", value.Account.PerformancePaused)
				if scenario == "shadow" {
					require.EqualValues(t, 8, value.Parent.ID)
					require.NotNil(t, value.Parent.Proxy)
				}
			}
			collector.Finish(200, false)
			collector.WhenFinished(func(s requesttiming.Snapshot) {
				require.Equal(t, 1, s.IO["sql_turn_admission"].Calls)
				require.Equal(t, 1, s.IO["sql_turn_admission"].WaitSamples)
			})
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestOpenAITurnAdmissionMissingParentFailsClosed(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	mock.ExpectQuery(regexp.QuoteMeta(openAITurnAdmissionSQL)).WillReturnRows(sqlmock.NewRows([]string{"account", "proxy", "groups", "paused", "managed"}).AddRow(`{"id":7,"parent_account_id":8,"quota_dimension":"spark"}`, nil, `[]`, false, false))
	_, _, err = (&accountRepository{sql: db}).GetOpenAITurnAdmission(context.Background(), 7)
	require.ErrorIs(t, err, service.ErrAccountNotFound)
	require.NoError(t, mock.ExpectationsWereMet())
}
