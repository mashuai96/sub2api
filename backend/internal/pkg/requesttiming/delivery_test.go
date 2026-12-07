package requesttiming

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDeliveryCancellationAndFlushOrder(t *testing.T) {
	for _, tc := range []struct {
		cancel, flush float64
		want          string
	}{{1, 2, "canceled_before_terminal_flush"}, {2, 1, "terminal_flushed_then_canceled"}, {1, 1, "terminal_flushed_and_canceled_order_unknown"}} {
		d := deriveDelivery(Snapshot{Terminal: "completed", TerminalFlushed: "response.completed", Events: map[string]float64{"ingress_context_canceled": tc.cancel, "terminal_output_flush": tc.flush}, Delivery: &DeliveryEvidence{CancellationObserved: true}})
		require.Equal(t, tc.want, d.State)
		require.True(t, d.TerminalFlushOK)
		require.Equal(t, "application_to_next_hop_not_end_client_ack", d.Scope)
	}
	require.False(t, deriveDelivery(Snapshot{}).CancellationObserved)
}

func TestDeliveryWatcherIsBoundedAndPreservesWriteErrors(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	c := New(time.Now(), -1)
	stop := c.WatchCancellation(ctx)
	c.Written(time.Now(), 0, io.ErrShortWrite, false)
	cancel()
	stop()
	stop()
	var got Snapshot
	c.WhenFinished(func(s Snapshot) { got = s })
	c.Finish(200, true)
	require.True(t, got.Delivery.CancellationObserved)
	require.True(t, got.Delivery.IngressCanceled)
	require.NotEmpty(t, got.Delivery.ErrorKind)
	require.Equal(t, "downstream_write_failed", got.Delivery.State)
	require.Contains(t, got.Events, "downstream_write_error")
	require.Contains(t, got.Events, "ingress_context_canceled")
	require.NotContains(t, got.Events, "first_flush")
}
