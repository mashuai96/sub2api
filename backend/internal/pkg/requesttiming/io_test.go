package requesttiming

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestIOObservationBoundedConcurrentMetadata(t *testing.T) {
	c := New(time.Now(), 0)
	ctx := WithIOPhase(With(context.Background(), c), "selection")
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 200 {
				RecordWireIO(ctx, "redis_pipeline", time.Millisecond, false, 4)
			}
		}()
	}
	wg.Wait()
	RecordIO(ctx, "SELECT secret", time.Second, nil, 0, false)
	for i := 0; i < 80; i++ {
		RecordIO(ctx, fmt.Sprintf("sql_%d", i), time.Millisecond, nil, 0, false)
	}
	c.Finish(200, false)
	c.WhenFinished(func(s Snapshot) {
		require.True(t, s.Truncated)
		require.Len(t, s.IO, 64)
		require.Equal(t, 1024, s.IO["selection_redis_pipeline"].Calls)
		require.Equal(t, 4096, s.IO["selection_redis_pipeline"].Commands)
		require.NotContains(t, s.IO, "SELECT secret")
		delete(s.IO, "selection_redis_pipeline")
	})
	c.WhenFinished(func(s Snapshot) { require.Contains(t, s.IO, "selection_redis_pipeline") })
}
