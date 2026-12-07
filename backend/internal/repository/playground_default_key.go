package repository

import (
	"context"

	dbent "github.com/Wei-Shaw/sub2api/ent"
)

// Keep spare database connections for the existing permission/group reads inside
// the callback. Waiting owner locks must not occupy the complete SQL pool.
var playgroundKeyLockSlots = make(chan struct{}, 2)

// Serialize only initial playground key creation for the same user, across
// instances. Normal key creation and business records keep their existing paths.
func (r *apiKeyRepository) WithPlaygroundKeyLock(ctx context.Context, userID int64, fn func(context.Context) error) error {
	select {
	case playgroundKeyLockSlots <- struct{}{}:
		defer func() { <-playgroundKeyLockSlots }()
	case <-ctx.Done():
		return ctx.Err()
	}
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.Client().ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('playground-default-key:' || $1::text, 0))`, userID); err != nil {
		return err
	}
	if err = fn(dbent.NewTxContext(ctx, tx)); err != nil {
		return err
	}
	return tx.Commit()
}
