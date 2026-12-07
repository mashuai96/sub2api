package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
)

// Acquire explicitly only for sampled requests, so request-local pool waiting
// is measurable without attributing other requests' DBStats to this request.
func observedQuery(ctx context.Context, executor sqlExecutor, operation, query string, args ...any) (*sql.Rows, func(), error) {
	start := time.Now()
	var wait *time.Duration
	var conn *sql.Conn
	if db, ok := executor.(*sql.DB); ok && requesttiming.From(ctx) != nil {
		var err error
		conn, err = db.Conn(ctx)
		duration := time.Since(start)
		wait = &duration
		if err != nil {
			requesttiming.RecordIO(ctx, operation, duration, wait, 0, true)
			return nil, func() {}, err
		}
		executor = conn
	}
	rows, err := executor.QueryContext(ctx, query, args...)
	requesttiming.RecordIO(ctx, operation, time.Since(start), wait, 0, err != nil)
	if err != nil {
		if conn != nil {
			_ = conn.Close()
		}
		return nil, func() {}, err
	}
	return rows, func() {
		_ = rows.Close()
		if conn != nil {
			_ = conn.Close()
		}
	}, nil
}
