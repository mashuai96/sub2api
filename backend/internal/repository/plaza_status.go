package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type plazaStatusRepository struct{ db *sql.DB }

func NewPlazaStatusRepository(db *sql.DB) service.PlazaStatusRepository {
	return &plazaStatusRepository{db: db}
}

func (r *plazaStatusRepository) VideoFacts(ctx context.Context, ids []int64, start, end time.Time) ([]service.PlazaStatusFact, error) {
	// A single bounded aggregate reads no prompts, credentials, account names,
	// upstream addresses or error bodies. Completed duration includes queue time.
	rows, err := r.db.QueryContext(ctx, `SELECT group_id, model,
	 floor(extract(epoch FROM (created_at - $2::timestamptz)) / $4)::int,
	 count(*) FILTER (WHERE status='succeeded'),
	 count(*) FILTER (WHERE status='failed'),
	 count(*) FILTER (WHERE status IN ('queued','processing')),
	 COALESCE(sum(extract(epoch FROM (completed_at-created_at))) FILTER
	   (WHERE status='succeeded' AND completed_at>=created_at),0)::float8,
	 count(*) FILTER (WHERE status='succeeded' AND completed_at>=created_at),
	 max(created_at)
	 FROM video_tasks WHERE group_id=ANY($1) AND created_at >= $2 AND created_at < $3
	 GROUP BY 1,2,3`, pq.Array(ids), start, end, end.Sub(start).Seconds()/12)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []service.PlazaStatusFact{}
	for rows.Next() {
		var f service.PlazaStatusFact
		if err = rows.Scan(&f.GroupID, &f.Model, &f.Slot, &f.Completed, &f.Failed, &f.Pending, &f.DurationSum, &f.DurationCount, &f.LastAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
