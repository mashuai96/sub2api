package requesttiming

import (
	"context"
	"strings"
	"time"
)

// IOCount contains metadata only. WaitMS is measured connection acquisition,
// not the process-wide DBStats delta (which includes unrelated requests).
type IOCount struct {
	Calls       int     `json:"calls"`
	Commands    int     `json:"commands"`
	Errors      int     `json:"errors"`
	DurationMS  float64 `json:"duration_ms"`
	WaitMS      float64 `json:"pool_wait_ms"`
	WaitSamples int     `json:"pool_wait_samples"`
	Bytes       int64   `json:"bytes,omitempty"`
}

// RecordIO aggregates a bounded set of static operation names. Callers must
// never pass SQL, keys, addresses, credentials or user-supplied labels.
func RecordIO(ctx context.Context, operation string, elapsed time.Duration, wait *time.Duration, bytes int64, failed bool, commands ...int) {
	c := From(ctx)
	if c == nil || len(operation) == 0 || len(operation) > 64 || strings.IndexFunc(operation, func(r rune) bool {
		return r != '_' && (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}) >= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.finished {
		return
	}
	if c.data.IO == nil {
		c.data.IO = make(map[string]IOCount)
	}
	v, exists := c.data.IO[operation]
	if (!exists && len(c.data.IO) >= 64) || v.Calls >= 1024 {
		c.data.Truncated = true
		return
	}
	v.Calls++
	if len(commands) > 0 {
		v.Commands += max(commands[0], 0)
	} else {
		v.Commands++
	}
	if failed {
		v.Errors++
	}
	v.DurationMS += float64(max(elapsed, 0)) / float64(time.Millisecond)
	if wait != nil {
		v.WaitMS += float64(max(*wait, 0)) / float64(time.Millisecond)
		v.WaitSamples++
	}
	v.Bytes += max(bytes, 0)
	c.data.IO[operation] = v
}

type ioPhaseKey struct{}

func WithIOPhase(ctx context.Context, phase string) context.Context {
	return context.WithValue(ctx, ioPhaseKey{}, phase)
}

// Phase labels are fixed at the caller; no implicit shared span stack is used,
// since independent goroutines can have overlapping observations.
func RecordWireIO(ctx context.Context, operation string, elapsed time.Duration, failed bool, commands int) {
	if phase, ok := ctx.Value(ioPhaseKey{}).(string); ok && phase != "" {
		operation = phase + "_" + operation
	}
	RecordIO(ctx, operation, elapsed, nil, 0, failed, commands)
}
