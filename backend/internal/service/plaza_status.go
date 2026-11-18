package service

import (
	"context"
	"time"
)

// Plaza status observes persisted video tasks, never submission HTTP successes
// or paid probes. Visibility and model restrictions are applied before grouping.
type PlazaStatusFact struct {
	GroupID                    int64
	Model                      string
	Slot                       int
	Completed, Failed, Pending int64
	DurationSum                float64
	DurationCount              int64
	LastAt                     time.Time
}

type PlazaStatusRepository interface {
	VideoFacts(context.Context, []int64, time.Time, time.Time) ([]PlazaStatusFact, error)
}

type PlazaStatusService struct{ repo PlazaStatusRepository }

func NewPlazaStatusService(repo PlazaStatusRepository) *PlazaStatusService {
	return &PlazaStatusService{repo: repo}
}

type PlazaStatusMetrics struct {
	Completed      int64      `json:"completed"`
	Failed         int64      `json:"failed"`
	Pending        int64      `json:"pending"`
	SuccessRate    *float64   `json:"success_rate"`
	AverageSeconds *float64   `json:"average_seconds"`
	LastAt         *time.Time `json:"last_at"`
	State          string     `json:"state"`
	durationSum    float64
	durationCount  int64
}

type PlazaStatusModel struct {
	Name     string `json:"name"`
	Platform string `json:"platform"`
	PlazaStatusMetrics
}

type PlazaStatusGroup struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	PlazaStatusMetrics
	Models   []PlazaStatusModel   `json:"models"`
	Timeline []PlazaStatusMetrics `json:"timeline"`
}

type PlazaStatusResponse struct {
	GeneratedAt    time.Time          `json:"generated_at"`
	WindowStart    time.Time          `json:"window_start"`
	WindowMinutes  int                `json:"window_minutes"`
	SlotMinutes    int                `json:"slot_minutes"`
	MinimumSamples int                `json:"minimum_samples"`
	Groups         []PlazaStatusGroup `json:"groups"`
}

func (m *PlazaStatusMetrics) add(f PlazaStatusFact) {
	m.Completed += f.Completed
	m.Failed += f.Failed
	m.Pending += f.Pending
	m.durationSum += f.DurationSum
	m.durationCount += f.DurationCount
	if !f.LastAt.IsZero() && (m.LastAt == nil || m.LastAt.Before(f.LastAt)) {
		t := f.LastAt
		m.LastAt = &t
	}
}

func (m *PlazaStatusMetrics) finish() {
	m.State = "unknown"
	total := m.Completed + m.Failed
	if total > 0 {
		rate := 100 * float64(m.Completed) / float64(total)
		m.SuccessRate = &rate
		m.State = "insufficient"
		if total >= 3 {
			switch {
			case rate >= 95:
				m.State = "operational"
			case rate >= 80:
				m.State = "degraded"
			default:
				m.State = "failures"
			}
		}
	}
	if m.durationCount > 0 {
		seconds := m.durationSum / float64(m.durationCount)
		m.AverageSeconds = &seconds
	}
}

func (s *PlazaStatusService) Status(ctx context.Context, visible []PlazaGroup, now time.Time, minutes int) (*PlazaStatusResponse, error) {
	out := &PlazaStatusResponse{GeneratedAt: now, WindowStart: now.Add(-time.Duration(minutes) * time.Minute), WindowMinutes: minutes, SlotMinutes: minutes / 12, MinimumSamples: 3, Groups: []PlazaStatusGroup{}}
	ids := []int64{}
	type modelKey struct {
		group int64
		model string
	}
	positions := map[modelKey][2]int{}
	for _, g := range visible {
		row := PlazaStatusGroup{ID: g.ID, Name: g.Name, Models: []PlazaStatusModel{}, Timeline: make([]PlazaStatusMetrics, 12)}
		for _, m := range g.Models {
			if m.Pricing == nil || len(m.Pricing.VideoPriceRules) == 0 {
				continue
			}
			key := modelKey{g.ID, m.Name}
			if _, exists := positions[key]; exists {
				continue
			}
			positions[key] = [2]int{len(out.Groups), len(row.Models)}
			row.Models = append(row.Models, PlazaStatusModel{Name: m.Name, Platform: m.Platform})
		}
		if len(row.Models) > 0 {
			ids = append(ids, g.ID)
			out.Groups = append(out.Groups, row)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	facts, err := s.repo.VideoFacts(ctx, ids, out.WindowStart, now)
	if err != nil {
		return nil, err
	}
	for _, f := range facts {
		at, ok := positions[modelKey{f.GroupID, f.Model}]
		if !ok || f.Slot < 0 || f.Slot >= 12 {
			continue
		}
		row := &out.Groups[at[0]]
		row.add(f)
		row.Models[at[1]].add(f)
		row.Timeline[f.Slot].add(f)
	}
	for i := range out.Groups {
		row := &out.Groups[i]
		row.finish()
		for j := range row.Models {
			row.Models[j].finish()
		}
		for j := range row.Timeline {
			row.Timeline[j].finish()
		}
	}
	return out, nil
}
