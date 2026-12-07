package requesttiming

import (
	"context"
	"sync"
)

// DeliveryEvidence describes only the application's immediate downstream hop.
// Neither a successful Write nor Flush proves that the end client received it.
type DeliveryEvidence struct {
	State                string `json:"state"`
	Scope                string `json:"scope"`
	ErrorKind            string `json:"error_kind,omitempty"`
	TerminalRead         bool   `json:"terminal_read"`
	TerminalFlushOK      bool   `json:"terminal_flush_ok"`
	IngressCanceled      bool   `json:"ingress_canceled"`
	CancellationObserved bool   `json:"cancellation_observed"`
}

// WatchCancellation observes only the original ingress context. The returned
// stop waits for an already-started callback before the immutable snapshot.
func (c *Collector) WatchCancellation(ctx context.Context) func() {
	c.mu.Lock()
	if c.data.Delivery == nil {
		c.data.Delivery = &DeliveryEvidence{}
	}
	c.data.Delivery.CancellationObserved = true
	c.mu.Unlock()
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		c.mu.Lock()
		if !c.finished {
			c.event("ingress_context_canceled", c.now())
		}
		c.mu.Unlock()
		close(done)
	})
	var once sync.Once
	return func() {
		once.Do(func() {
			if !stop() {
				<-done
			}
			// Cancellation can race stop before the callback begins.
			if ctx.Err() != nil {
				c.mu.Lock()
				if !c.finished {
					c.event("ingress_context_canceled", c.now())
				}
				c.mu.Unlock()
			}
		})
	}
}

func deriveDelivery(s Snapshot) DeliveryEvidence {
	_, canceled := s.Events["ingress_context_canceled"]
	_, flushed := s.Events["terminal_output_flush"]
	d := DeliveryEvidence{State: "unknown", Scope: "application_to_next_hop_not_end_client_ack",
		TerminalRead: s.Terminal != "", TerminalFlushOK: flushed && s.TerminalFlushed != "",
		IngressCanceled: canceled}
	if s.Delivery != nil {
		d.ErrorKind = s.Delivery.ErrorKind
		d.CancellationObserved = s.Delivery.CancellationObserved
	}
	switch {
	case s.DownstreamError:
		d.State = "downstream_write_failed"
		if d.TerminalFlushOK {
			d.State = "terminal_flushed_then_write_failed"
		}
	case d.TerminalFlushOK && canceled:
		if s.Events["ingress_context_canceled"] < s.Events["terminal_output_flush"] {
			d.State = "canceled_before_terminal_flush"
		} else if s.Events["ingress_context_canceled"] > s.Events["terminal_output_flush"] {
			d.State = "terminal_flushed_then_canceled"
		} else {
			d.State = "terminal_flushed_and_canceled_order_unknown"
		}
	case d.TerminalFlushOK:
		d.State = "terminal_flushed_to_next_hop"
	case canceled:
		d.State = "canceled_without_terminal_flush"
	case d.TerminalRead:
		d.State = "upstream_terminal_delivery_unknown"
	}
	return d
}
