package repository

import (
	"fmt"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestVideoAccountInUseConflict(t *testing.T) {
	dbErr := &pq.Error{Code: "23514", Message: "VIDEO_ACCOUNT_IN_USE: internal trigger details"}
	err := translatePersistenceError(fmt.Errorf("account update: %w", dbErr), nil, nil)
	var conflict *infraerrors.ApplicationError
	require.ErrorAs(t, err, &conflict)
	require.Equal(t, "VIDEO_ACCOUNT_IN_USE", conflict.Reason)
	require.NotContains(t, conflict.Message, "internal trigger")
	other := &pq.Error{Code: "23514", Message: "another check"}
	require.Same(t, other, translatePersistenceError(other, nil, nil))
}
