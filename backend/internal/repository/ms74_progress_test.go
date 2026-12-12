//go:build unit

package repository

import (
	"context"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestMS74ProgressCAS(t *testing.T) {
	s, rd := newHTTPResponseOwnerTestCache(t)
	ctx := context.Background()
	id, ok, err := s.ACXReserveHead(ctx, "branch-a", "first")
	require.NoError(t, err)
	require.True(t, ok)
	require.Empty(t, id)
	require.NoError(t, s.ACXFinishHead(ctx, "branch-a", "first", "previous"))
	p, ok, e := s.ACXReserveHead(ctx, "branch-a", "next")
	require.NoError(t, e)
	require.True(t, ok)
	require.Equal(t, "previous", p)
	p, ok, _ = s.ACXReserveHead(ctx, "branch-b", "other")
	require.True(t, ok)
	require.Empty(t, p)
	_, ok, _ = s.ACXReserveHead(ctx, "branch-a", "conflict")
	require.False(t, ok)
	require.NoError(t, s.ACXFinishHead(ctx, "branch-a", "next", "late"))
	_, ok, _ = s.ACXReserveHead(ctx, "branch-a", "third")
	require.False(t, ok)
	rd.FastForward(31 * time.Minute)
	p, ok, _ = s.ACXReserveHead(ctx, "branch-a", "fresh")
	require.True(t, ok)
	require.Empty(t, p)
}
