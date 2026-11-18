package repository

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

var _ service.UserUsageViewRepository = (*userRepository)(nil)

func (r *userRepository) GetUsageView(ctx context.Context, userID int64) (string, error) {
	var mode string
	rows, err := txAwareSQLExecutor(ctx, r.sql, r.client).QueryContext(ctx, `SELECT COALESCE(p.view_mode, 'default')
        FROM users u LEFT JOIN user_usage_preferences p ON p.user_id = u.id
        WHERE u.id = $1 AND u.deleted_at IS NULL`, userID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return "", err
		}
		return "", service.ErrUserNotFound
	}
	if err := rows.Scan(&mode); err != nil {
		return "", err
	}
	return mode, rows.Err()
}

func (r *userRepository) SetUsageView(ctx context.Context, userID int64, mode string) error {
	if mode == service.UsageViewDefault {
		// Return the live target even if there was no override to delete.
		rows, err := txAwareSQLExecutor(ctx, r.sql, r.client).QueryContext(ctx, `WITH target AS (
            SELECT id FROM users WHERE id = $1 AND deleted_at IS NULL
        ), removed AS (
            DELETE FROM user_usage_preferences WHERE user_id IN (SELECT id FROM target)
        ) SELECT id FROM target`, userID)
		if err != nil {
			return err
		}
		defer rows.Close()
		if !rows.Next() {
			if err := rows.Err(); err != nil {
				return err
			}
			return service.ErrUserNotFound
		}
		return rows.Err()
	}
	result, err := txAwareSQLExecutor(ctx, r.sql, r.client).ExecContext(ctx, `INSERT INTO user_usage_preferences (user_id, view_mode)
        SELECT id, $2 FROM users WHERE id = $1 AND deleted_at IS NULL
        ON CONFLICT (user_id) DO UPDATE SET view_mode = EXCLUDED.view_mode, updated_at = NOW()`, userID, mode)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return service.ErrUserNotFound
	}
	return err
}
