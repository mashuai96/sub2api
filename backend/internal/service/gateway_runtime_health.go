package service

import (
	"sync"
	"sync/atomic"
	"time"
)

var gatewayRuntimeSince = time.Now().UTC()

// Closed vocabulary: never allocate metric labels from a request, key or account.
var gatewayRuntimeCounters = map[string]*atomic.Uint64{
	"ignored_count_tokens": {}, "ignored_cancelled": {}, "ignored_no_account": {}, "ignored_auth": {}, "ignored_balance": {},
	"audit_skipped": {}, "audit_warnings": {}, "audit_override_skipped": {},
	"queue_gateway": {}, "queue_key": {}, "queue_timeout": {},
	"usage_rejected": {}, "usage_accepted_missing": {}, "usage_unknown": {},
	"chat_limit_converted": {}, "half_open": {}, "half_open_busy": {},
}

func CountGatewayEvent(name string) {
	if c := gatewayRuntimeCounters[name]; c != nil {
		c.Add(1)
	}
}
func gatewayRuntimeSnapshot() map[string]uint64 {
	out := make(map[string]uint64, len(gatewayRuntimeCounters))
	for name, c := range gatewayRuntimeCounters {
		out[name] = c.Load()
	}
	return out
}

// The runtime snapshot is refreshed even without a configuration change.
// Rate-limit by actual generation, not by snapshot identity.
type auditWarningWindow struct {
	mu      sync.Mutex
	digest  [32]byte
	last    time.Time
	skipped uint64
}

func (w *auditWarningWindow) observe(digest [32]byte, now time.Time) (uint64, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.digest != digest || now.Before(w.last) {
		w.digest = digest
		w.last = time.Time{}
		w.skipped = 0
	}
	w.skipped++
	if !w.last.IsZero() && now.Sub(w.last) < 5*time.Minute {
		return 0, false
	}
	n := w.skipped
	w.last = now
	w.skipped = 0
	return n, true
}
