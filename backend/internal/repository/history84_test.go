//go:build unit

package repository

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOpenAI409History84Redis(t *testing.T) {
	c, redis := newHTTPResponseOwnerTestCache(t)
	ctx := context.Background()
	scope := func(i int) string { return strings.Repeat("a", 64) + ":" + fmt.Sprintf("%064x", i) }
	put := func(i int, proof string, ttl time.Duration) {
		token := fmt.Sprintf("pending:%d", i)
		require.NoError(t, c.ReserveOpenAIToolProvenance(ctx, scope(i), token, ttl))
		require.NoError(t, c.FinishOpenAIToolProvenance(ctx, scope(i), token, proof, true, ttl))
	}
	const discovery = `{"catalog_call":true,"version":1,"call":"fixture"}`
	put(0, discovery, time.Minute)
	for i := 1; i <= 145; i++ {
		put(i, `{"version":1,"call":"regular"}`, time.Minute*2)
	}
	v, err := c.GetOpenAIToolProvenance(ctx, scope(0))
	require.NoError(t, err)
	require.Equal(t, discovery, v)
	_, idx, err := openAIToolProvenanceKeys(scope(0))
	require.NoError(t, err)
	require.EqualValues(t, 128, c.rdb.ZCard(ctx, idx).Val())
	redis.FastForward(61 * time.Second)
	v, err = c.GetOpenAIToolProvenance(ctx, scope(0))
	require.NoError(t, err)
	require.Empty(t, v)
}
