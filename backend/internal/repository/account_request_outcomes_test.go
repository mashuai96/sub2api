package repository

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAccountRequestOutcomesEmptyAndMeasuredZero(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	now := time.Now()
	since := now.Add(-time.Hour)
	mock.ExpectQuery("WITH traces AS MATERIALIZED").WithArgs("{7,8}", since, now).WillReturnRows(sqlmock.NewRows([]string{"id", "total", "known", "failed", "policy", "stream", "cancel", "incomplete", "unknown"}).AddRow(7, 4, 4, 0, 0, 0, 0, 0, 0))
	got, err := readAccountRequestOutcomes(context.Background(), db, []int64{7, 8}, since, now)
	require.NoError(t, err)
	require.NotNil(t, got[7].Percent)
	require.Zero(t, *got[7].Percent)
	require.Nil(t, got[8].Percent)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAccountRequestOutcomesCacheSurvivesRefreshAndIsolatesOldVersion(t *testing.T) {
	_, client := displayRedis(t)
	now := time.Now()
	pct := 25.0
	c := newAccountPerformanceDisplayCache(client, "outcome-test", func(context.Context, []int64, int, time.Time) (map[int64]service.AccountPerformance, error) {
		return map[int64]service.AccountPerformance{7: {AccountID: 7, RequestOutcomes: &service.AccountRequestOutcomes{Source: "persisted_responses_traces", Total: 4, Known: 4, Failures: 1, StreamFailures: 1, Percent: &pct}}}, nil
	})
	defer c.stop()
	job := performanceDisplayJob{7, 60}
	require.Contains(t, c.key(job), "account-performance:v2:")
	c.refresh([]performanceDisplayJob{job})
	cached, _, err := c.lookup(context.Background(), []performanceDisplayJob{job}, now.Add(time.Second))
	require.NoError(t, err)
	require.EqualValues(t, 1, cached[7].RequestOutcomes.StreamFailures)
	raw, err := json.Marshal(cached[7])
	require.NoError(t, err)
	require.Contains(t, string(raw), `"request_outcomes"`)
}
