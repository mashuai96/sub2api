package service

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
)

const acxHistoryAck = "X-ACX-History-Ack"
const acxLocalAffinity = "X-Codex2API-Affinity-Key"

type acxAliasIdentityKey struct{}

// A small local cache of opaque hints. Losing it (including a slot change)
// never forces a refusal. The producer still verifies the entire transcript,
// authorization, controls and credential generation before using a hint.
type historyReceipts struct {
	mu     sync.Mutex
	latest map[string]historyReceipt
}
type historyReceipt struct {
	id    string
	until time.Time
}

func (h *historyReceipts) read(scope string, now time.Time) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if last, ok := h.latest[scope]; ok {
		if now.Before(last.until) {
			return "1." + last.id
		}
		delete(h.latest, scope)
	}
	return "1"
}
func (h *historyReceipts) note(scope, id string, d requesttiming.Snapshot, now time.Time) {
	if scope == "" || !acxHeadValid(id) || d.Status != 200 || d.Outcome != "success" || d.Canceled || d.ClientDisconnect || d.DownstreamError ||
		d.Terminal != "completed" || d.TerminalFlushed != "response.completed" || d.Delivery == nil || d.Delivery.State != "terminal_flushed_to_next_hop" ||
		d.StreamTail == nil || d.StreamTail.GatewayIDHash != requesttiming.IDHash(id) {
		return
	}
	hash := sha256.Sum256([]byte("acx-delivered/v1:" + id))
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.latest == nil {
		h.latest = make(map[string]historyReceipt)
	}
	if _, ok := h.latest[scope]; !ok && len(h.latest) >= 8192 {
		// Bounded opportunistic eviction; pressure may only suppress a hint.
		budget := 32
		for k, r := range h.latest {
			if !now.Before(r.until) {
				delete(h.latest, k)
				break
			}
			budget--
			if budget == 0 {
				break
			}
		}
		if len(h.latest) >= 8192 {
			return
		}
	}
	h.latest[scope] = historyReceipt{hex.EncodeToString(hash[:]), now.Add(30 * time.Minute)}
}

func (s *OpenAIGatewayService) prepareHistoryReceipt(r *http.Request, a *Account, secret, scope string) func(*http.Response, error) {
	collector := requesttiming.From(r.Context())
	if collector == nil || scope == "" || r.URL.RawQuery != "" || r.URL.RawPath != "" || a.ID <= 0 || r.Response != nil ||
		(r.URL.Path != "/v1/responses" && r.URL.Path != "/responses") || !s.trustedACXAccount(a) || !sameACXOrigin(r, s.cfg.Gateway.ACXRecoveryOrigins) {
		return nil
	}
	ns := keyedACX(secret, strings.Join([]string{"ack/v1", scope, strconv.FormatInt(a.ID, 10), r.URL.String()}, "\n"))
	// This private, opaque affinity never becomes the provider session ID.
	// The source identity was validated before filtering request headers.
	if alias, _ := r.Context().Value(acxAliasIdentityKey{}).(bool); alias &&
		r.Header.Get("Session-Id") == "" && r.Header.Get("Session_id") == "" &&
		r.Header.Get("Conversation-Id") == "" && r.Header.Get("Conversation_id") == "" &&
		r.Header.Get("Idempotency-Key") == "" && r.Header.Get("X-Session-Id") == "" && r.Header.Get("X-Session-Affinity") == "" {
		r.Header.Set(acxLocalAffinity, keyedACX(secret, "affinity/v1:"+ns))
	}
	r.Header.Set(acxHistoryAck, s.acxCaps.delivered.read(ns, time.Now()))
	return func(resp *http.Response, err error) {
		if err != nil || resp == nil || resp.StatusCode != http.StatusOK || resp.Request == nil || resp.Request.Response != nil || resp.Request.URL == nil ||
			resp.Request.URL.String() != r.URL.String() || resp.Request.Header.Get("X-ACX-History-Scope") != scope || !s.acxRecoveryRequest(a, resp.Request) {
			return
		}
		ids := resp.Header.Values("X-Codex2API-Request-ID")
		if len(ids) != 1 || !acxHeadValid(ids[0]) {
			return
		}
		id := ids[0]
		collector.WhenFinished(func(d requesttiming.Snapshot) { s.acxCaps.delivered.note(ns, id, d, time.Now()) })
	}
}
