package requesttiming

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBodyWorkBoundedAndSnapshotIndependent(t *testing.T) {
	c := New(time.Now(), -1)
	ctx := With(context.Background(), c)
	BodyWork(ctx, "untrusted-name", 123)
	BodyWork(ctx, "wire_body_copy", -1)
	BodyWork(ctx, "wire_body_borrow", 456)
	SetPayloadShape(ctx, PayloadShape{Bytes: 456})
	SetPayloadShape(ctx, PayloadShape{Bytes: 99})
	first := c.snapshot()
	require.Len(t, first.BodyWork, 1)
	require.EqualValues(t, 456, first.PayloadShape.Bytes)
	first.BodyWork["wire_body_borrow"] = BodyWorkCount{}
	first.PayloadShape.Bytes = 0
	second := c.snapshot()
	require.EqualValues(t, 456, second.BodyWork["wire_body_borrow"].Bytes)
	require.EqualValues(t, 456, second.PayloadShape.Bytes)
	c.Finish(200, false)
	BodyWork(ctx, "wire_body_copy", 99)
	require.Len(t, c.snapshot().BodyWork, 1)
}

func TestBodyWorkSpanRetainsAttempt(t *testing.T) {
	c := New(time.Now(), -1)
	req, err := http.NewRequestWithContext(With(context.Background(), c), http.MethodPost, "http://fixture.invalid", nil)
	require.NoError(t, err)
	req, _ = StartAttempt(req, 1, 0)
	Observe(req.Context(), "history_input_digest")()
	require.Equal(t, 1, c.snapshot().Spans[0].Attempt)
	ctx := context.WithValue(req.Context(), attemptKey{}, (*Trace)(nil))
	Observe(ctx, "history_input_digest")()
	require.Zero(t, c.snapshot().Spans[1].Attempt)
}
