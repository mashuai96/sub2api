package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// Combine the two independent control reads without caching the authority.
// Every actual slot acquisition still reads the current committed state.
func (r *accountRepository) AccountSlotAuthority(ctx context.Context, ids []int64) (map[int64]service.AIOpsRuntime, error) {
	if r.sql == nil {
		return nil, errors.New("slot authority unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out := make(map[int64]service.AIOpsRuntime, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, closeRows, err := observedQuery(ctx, r.sql, "sql_slot_authority", `SELECT a.id,a.concurrency,a.load_factor,a.ai_ops_revision,
 (COALESCE(c.ai_paused,false) OR COALESCE(m.paused,false))
 FROM accounts a LEFT JOIN ai_ops_controls c ON c.account_id=a.id
 LEFT JOIN account_performance_monitors m ON m.account_id=a.id
 WHERE a.id=ANY($1) AND a.deleted_at IS NULL`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer closeRows()
	for rows.Next() {
		var id int64
		var value service.AIOpsRuntime
		var load sql.NullInt64
		if err := rows.Scan(&id, &value.Concurrency, &load, &value.Revision, &value.Paused); err != nil {
			return nil, err
		}
		if load.Valid {
			n := int(load.Int64)
			value.LoadFactor = &n
		}
		out[id] = value
	}
	return out, rows.Err()
}
