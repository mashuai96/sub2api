package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/google/uuid"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// The head is a gateway UUID, never a provider response pointer. The opaque
// scope includes the authenticated principal; client session IDs alone can
// never select a different customer's history on a shared ACX credential.
type ACXHeadCache interface {
	ACXReserveHead(context.Context, string, string) (string, bool, error)
	ACXFinishHead(context.Context, string, string, string) error
}
type acxScopeKey struct{}
type acxScope struct {
	principal string
	collector *requesttiming.Collector
}

func keyedACX(key, data string) string {
	h := hmac.New(sha256.New, []byte(key))
	h.Write([]byte(data))
	return hex.EncodeToString(h.Sum(nil))
}
func oneIdentity(h http.Header, names ...string) (string, bool) {
	var s string
	for _, name := range names {
		for _, v := range h.Values(name) {
			v = strings.TrimSpace(v)
			if len(v) > 256 || v == "" || strings.ContainsAny(v, ",\r\n") || (s != "" && v != s) {
				return "", false
			}
			s = v
		}
	}
	return s, true
}
func (s *OpenAIGatewayService) WithACXProgress(ctx context.Context, h http.Header, key *APIKey, model string) context.Context {
	if s == nil || s.cfg == nil || key == nil || key.UserID <= 0 || key.ID <= 0 || key.GroupID == nil || *key.GroupID <= 0 || len(s.cfg.JWT.Secret) < 32 || strings.Trim(s.cfg.JWT.Secret, "0") == "" || model == "" || requesttiming.From(ctx) == nil || os.Getenv("SUBMS_ACX_PROGRESS") == "off" {
		return ctx
	}
	session, ok := oneIdentity(h, "Session-Id", "Session_id")
	if !ok || session == "" {
		return ctx
	}
	branch, ok := oneIdentity(h, "X-Codex-Thread-Id", "Thread-Id", "Thread_id")
	if !ok {
		return ctx
	}
	parent, ok := oneIdentity(h, "X-Codex-Parent-Thread-Id")
	if !ok || parent != "" && branch == "" {
		return ctx
	}
	// An explicit branch or a distinct session is required. Do not treat a
	// parent thread as authorization to inherit the parent's checkpoint.
	if branch == "" {
		branch = session
	}
	scope, _ := json.Marshal([]any{"sub-acx-progress/v1", key.UserID, key.ID, *key.GroupID, model, session, branch, parent})
	return context.WithValue(ctx, acxScopeKey{}, acxScope{keyedACX(s.cfg.JWT.Secret, string(scope)), requesttiming.From(ctx)})
}
func stripACX(h http.Header) {
	for key := range h {
		if strings.HasPrefix(strings.ToLower(key), "x-acx-") {
			delete(h, key)
		}
	}
}
func acxHeadValid(id string) bool {
	v, err := uuid.Parse(id)
	return err == nil && v.Version() == 7 && v.Variant() == uuid.RFC4122 && v.String() == id
}

type acxCapabilityCache struct {
	mu             sync.Mutex
	entries        map[string]time.Time
	conflicts      map[string]time.Time
	clarifications map[string]string
}

func (a *acxCapabilityCache) supports(k string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Now().Before(a.entries[k])
}
func (a *acxCapabilityCache) set(k string, ok bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !ok {
		delete(a.entries, k)
		return
	}
	if a.entries == nil || len(a.entries) >= 512 {
		a.entries = make(map[string]time.Time)
	}
	a.entries[k] = time.Now().Add(2 * time.Minute)
}
func acxBodyProof(req *http.Request, key, scope, parent string) string {
	if req.GetBody == nil || req.Header.Get("Content-Encoding") != "" || req.ContentLength <= 0 || req.ContentLength > 16<<20 {
		return ""
	}
	r, err := req.GetBody()
	if err != nil {
		return ""
	}
	defer r.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(r, req.ContentLength+1))
	if err != nil || n != req.ContentLength {
		return ""
	}
	return keyedACX(key, "v1\n"+scope+"\n"+parent+"\n"+hex.EncodeToString(h.Sum(nil)))
}
func (s *OpenAIGatewayService) prepareACXProgress(r *http.Request, account *Account) func(*http.Response, error) {
	noop := func(*http.Response, error) {}
	if s == nil || s.cfg == nil || account == nil || r == nil || r.URL == nil || r.Method != http.MethodPost || r.Header.Get(acxRecoveryVersionHeader) != "1" || account.Type != AccountTypeAPIKey || account.Platform != PlatformOpenAI {
		return noop
	}
	// Revalidate after any adapter/URL rewriting and refuse redirects to a
	// different host. Only the configured recovery origins can advertise v1.
	if applyOpenAIRecoveryHeaders(r, account, time.Now(), s.cfg.Gateway.ACXRecoveryOrigins...).Header.Get(acxRecoveryVersionHeader) != "1" {
		return noop
	}
	auth := r.Header.Get("Authorization")
	if len(r.Header.Values("Authorization")) != 1 || !strings.HasPrefix(auth, "Bearer ") {
		return noop
	}
	secret := strings.TrimPrefix(auth, "Bearer ")
	if secret == "" || strings.TrimSpace(secret) != secret {
		return noop
	}
	scope, _ := r.Context().Value(acxScopeKey{}).(acxScope)
	if scope.principal != "" && s.acxRecoveryRequest(account, r) && account.ProxyID == nil && !account.OpenAIRequestProxyEnabled() {
		r.Header.Set("X-ACX-History-Scope", keyedACX(secret, "history/v1:"+scope.principal))
	}
	origin := r.URL.Scheme + "://" + r.URL.Host
	capkey := keyedACX(secret, origin+"\n"+account.GetBaseURL())
	store, ok := s.cache.(ACXHeadCache)
	var lease, head, ns string
	if ok && scope.principal != "" && scope.collector != nil && s.acxCaps.supports(capkey) {
		ns = keyedACX(scope.principal, capkey)
		candidate := uuid.NewString()
		ctx, cancel := context.WithTimeout(r.Context(), 100*time.Millisecond)
		parent, reserved, err := store.ACXReserveHead(ctx, ns, candidate)
		cancel()
		if err == nil && reserved {
			lease = candidate
			if parent == "" || acxHeadValid(parent) {
				if proof := acxBodyProof(r, secret, ns, parent); proof != "" {
					r.Header.Set("X-ACX-Progress-Scope", ns)
					if parent != "" {
						r.Header.Set("X-ACX-Progress-Parent", parent)
					}
					r.Header.Set("X-ACX-Progress-Proof", proof)
				}
			}
		}
	}
	return func(resp *http.Response, err error) {
		if resp != nil {
			if resp.StatusCode == http.StatusConflict {
				logACXToolConflict(r)
			}
			gateway := resp.Header.Get("X-Codex2API-Request-ID")
			requesttiming.Correlate(r.Context(), resp.Header.Get("X-Request-ID"), gateway)
			supported := len(resp.Header.Values("X-ACX-Progress-Version")) == 1 && resp.Header.Get("X-ACX-Progress-Version") == "1"
			s.acxCaps.set(capkey, supported)
			stripACX(resp.Header)
			if err == nil && supported && resp.StatusCode == 200 && len(resp.Header.Values("X-Codex2API-Request-ID")) == 1 && acxHeadValid(gateway) && r.Header.Get("X-ACX-Progress-Proof") != "" {
				head = gateway
			}
		}
		if lease == "" {
			return
		}
		scope.collector.WhenFinished(func(d requesttiming.Snapshot) {
			if d.Status != 200 || d.Outcome != "success" || d.Canceled || d.ClientDisconnect || d.DownstreamError || d.Terminal != "completed" || d.TerminalFlushed != "response.completed" || d.Delivery == nil || d.Delivery.State != "terminal_flushed_to_next_hop" || d.StreamTail == nil || d.StreamTail.GatewayIDHash != requesttiming.IDHash(head) {
				head = ""
			}
			ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
			defer cancel()
			_ = store.ACXFinishHead(ctx, ns, lease, head)
		})
	}
}
