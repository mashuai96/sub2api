package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type plazaStatusFake struct {
	facts []PlazaStatusFact
	ids   []int64
	err   error
}

func (r *plazaStatusFake) VideoFacts(_ context.Context, ids []int64, _, _ time.Time) ([]PlazaStatusFact, error) {
	r.ids = ids
	return r.facts, r.err
}

func TestPlazaStatusFinalOutcomesAndVisibility(t *testing.T) {
	now := time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC)
	repo := &plazaStatusFake{facts: []PlazaStatusFact{
		{GroupID: 1, Model: "visible", Slot: 11, Completed: 3, Pending: 10, DurationSum: 180, DurationCount: 2, LastAt: now.Add(-time.Minute)},
		{GroupID: 1, Model: "visible", Slot: 10, Failed: 1},
		{GroupID: 1, Model: "denied", Slot: 11, Failed: 999},
		{GroupID: 9, Model: "visible", Slot: 11, Failed: 999},
	}}
	group := PlazaGroup{ID: 1, Name: "Public", Models: []PlazaModel{{Name: "visible", Platform: "openai", Pricing: &ChannelModelPricing{VideoPriceRules: []VideoPriceRule{{Mode: "per_second", UnitPrice: 1}}}}}}
	out, err := NewPlazaStatusService(repo).Status(context.Background(), []PlazaGroup{group}, now, 60)
	require.NoError(t, err)
	require.Equal(t, []int64{1}, repo.ids)
	require.Len(t, out.Groups, 1)
	g := out.Groups[0]
	require.EqualValues(t, 3, g.Completed)
	require.EqualValues(t, 1, g.Failed)
	require.EqualValues(t, 10, g.Pending)
	require.Equal(t, 75.0, *g.SuccessRate)
	require.Equal(t, 90.0, *g.AverageSeconds)
	require.Equal(t, "failures", g.State)
	require.Equal(t, "operational", g.Timeline[11].State)
	require.Equal(t, "insufficient", g.Timeline[10].State)
	require.Equal(t, "unknown", g.Timeline[0].State)
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "denied")
	require.NotContains(t, string(raw), "durationSum")
}

func TestPlazaStatusThresholdsAndMissingEvidence(t *testing.T) {
	for _, tc := range []struct {
		successes, failures, pending int64
		state                        string
		rate                         *float64
	}{
		{0, 0, 7, "unknown", nil}, {1, 0, 0, "insufficient", nil}, {0, 2, 0, "insufficient", nil},
		{19, 1, 0, "operational", nil}, {4, 1, 0, "degraded", nil}, {3, 2, 0, "failures", nil},
	} {
		m := PlazaStatusMetrics{Completed: tc.successes, Failed: tc.failures, Pending: tc.pending}
		m.finish()
		require.Equal(t, tc.state, m.State)
		require.Nil(t, m.AverageSeconds)
		if tc.successes+tc.failures == 0 {
			require.Nil(t, m.SuccessRate)
		}
	}
}

func TestPlazaStatusNoVisibleGroupsAndStorageFailure(t *testing.T) {
	repo := &plazaStatusFake{err: errors.New("storage unavailable")}
	s := NewPlazaStatusService(repo)
	out, err := s.Status(context.Background(), nil, time.Now(), 60)
	require.NoError(t, err)
	require.Empty(t, out.Groups)
	require.Nil(t, repo.ids)
	_, err = s.Status(context.Background(), []PlazaGroup{{ID: 1, Models: []PlazaModel{{Name: "video", Pricing: &ChannelModelPricing{VideoPriceRules: []VideoPriceRule{{Mode: "per_second", UnitPrice: 1}}}}}}}, time.Now(), 60)
	require.Error(t, err)
}
