// Package upstreamcontract provides opt-in group-scoped presentation and
// observation of upstream policy responses. Protocol truth, no-replay fences,
// and synthetic-probe billing exclusions are independent safety invariants.
package upstreamcontract

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

const SettingKey = "upstream_response_policy_v1"

type Settings struct {
	Enabled  bool    `json:"enabled"`
	Scope    string  `json:"scope"`
	GroupIDs []int64 `json:"group_ids"`
	Guidance bool    `json:"guidance"`
	Monitor  bool    `json:"monitor"`
}

func DefaultSettings() Settings {
	return Settings{Enabled: true, Scope: "all", GroupIDs: []int64{}, Guidance: true, Monitor: true}
}

func (s Settings) Validate() error {
	if s.Scope != "all" && s.Scope != "selected" {
		return errors.New("scope must be all or selected")
	}
	if len(s.GroupIDs) > 1000 {
		return errors.New("at most 1000 groups can be selected")
	}
	seen := map[int64]bool{}
	for _, id := range s.GroupIDs {
		if id <= 0 || seen[id] {
			return errors.New("group IDs must be unique positive integers")
		}
		seen[id] = true
	}
	if s.Enabled && s.Scope == "selected" && len(s.GroupIDs) == 0 {
		return errors.New("select at least one group or disable the policy")
	}
	return nil
}

func (s Settings) Applies(groupID int64) bool {
	if !s.Enabled || groupID <= 0 {
		return false
	}
	if s.Scope == "all" {
		return true
	}
	if s.Scope != "selected" {
		return false
	}
	for _, id := range s.GroupIDs {
		if id == groupID {
			return true
		}
	}
	return false
}

type SettingsRepository interface {
	GetMultiple(context.Context, []string) (map[string]string, error)
	Set(context.Context, string, string) error
}

type Manager struct {
	repo      SettingsRepository
	db        *sql.DB
	mu        sync.Mutex
	cached    Settings
	expires   time.Time
	cacheErr  error
	active    chan struct{}
	dropped   atomic.Uint64
	failed    atomic.Uint64
	oversized atomic.Uint64
}

func New(repo SettingsRepository, db *sql.DB) *Manager {
	return &Manager{repo: repo, db: db, active: make(chan struct{}, 32)}
}

func clone(s Settings) Settings { s.GroupIDs = append([]int64{}, s.GroupIDs...); return s }

func (m *Manager) read(ctx context.Context) (Settings, error) {
	if m == nil || m.repo == nil {
		return Settings{}, errors.New("policy settings unavailable")
	}
	values, err := m.repo.GetMultiple(ctx, []string{SettingKey})
	if err != nil {
		return Settings{}, err
	}
	if values[SettingKey] == "" {
		return DefaultSettings(), nil
	}
	var s Settings
	if err = json.Unmarshal([]byte(values[SettingKey]), &s); err != nil {
		return Settings{}, fmt.Errorf("invalid stored upstream response policy")
	}
	return s, s.Validate()
}

func (m *Manager) Get(ctx context.Context) (Settings, error) {
	if m == nil {
		return Settings{}, errors.New("policy unavailable")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	s, err := m.read(ctx)
	if err == nil {
		m.cached = clone(s)
		m.expires = time.Now().Add(5 * time.Second)
		m.cacheErr = nil
	}
	return s, err
}

// Configuration is cached for at most five seconds across slots. On a failed
// refresh, optional guidance/collection stop; existing gateway safety remains.
func (m *Manager) Runtime(ctx context.Context) Settings {
	if m == nil {
		return Settings{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if time.Now().Before(m.expires) {
		return clone(m.cached)
	}
	bounded, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	s, err := m.read(bounded)
	if err != nil {
		s = Settings{}
	}
	m.cached = clone(s)
	m.cacheErr = err
	m.expires = time.Now().Add(5 * time.Second)
	return clone(s)
}

func (m *Manager) Save(ctx context.Context, s Settings) (Settings, error) {
	if err := s.Validate(); err != nil {
		return s, err
	}
	if m == nil || m.repo == nil {
		return s, errors.New("policy unavailable")
	}
	s = clone(s)
	sort.Slice(s.GroupIDs, func(i, j int) bool { return s.GroupIDs[i] < s.GroupIDs[j] })
	encoded, err := json.Marshal(s)
	if err != nil {
		return s, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err = m.repo.Set(ctx, SettingKey, string(encoded)); err != nil {
		return s, err
	}
	m.cached = clone(s)
	m.expires = time.Now().Add(5 * time.Second)
	m.cacheErr = nil
	return clone(s), nil
}

// These counters are local process diagnostics, not persisted event totals.
type Health struct {
	Dropped           uint64 `json:"dropped"`
	WriteFailures     uint64 `json:"write_failures"`
	OversizedPayloads uint64 `json:"oversized_payloads"`
	SettingsAvailable bool   `json:"settings_available"`
}

func (m *Manager) Health() Health {
	m.mu.Lock()
	available := m.cacheErr == nil
	m.mu.Unlock()
	return Health{m.dropped.Load(), m.failed.Load(), m.oversized.Load(), available}
}

type scopeKey struct{}
type Scope struct {
	Settings Settings
	GroupID  int64
}

func WithScope(ctx context.Context, s Settings, groupID int64) context.Context {
	return context.WithValue(ctx, scopeKey{}, Scope{clone(s), groupID})
}
func GuidanceEnabled(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	s, ok := ctx.Value(scopeKey{}).(Scope)
	return ok && s.Settings.Guidance && s.Settings.Applies(s.GroupID)
}

// Fixed action codes avoid persisting or echoing arbitrary upstream messages.
func Action(reason string) string {
	switch reason {
	case "content_blocked", "content_blacklisted":
		return "revise_input"
	case "conversation_blocked", "conversation_context_error":
		return "repair_conversation"
	case "cc_attribution_missing", "cc_request_modified":
		return "check_forwarding"
	case "cc_not_claude_code":
		return "use_claude_code"
	case "cc_only_endpoint":
		return "use_messages_endpoint"
	case "audit_unavailable":
		return "wait_then_retry"
	case "probe_blocked", "probe_guard":
		return "send_business_request"
	case "refusal", "content_filter":
		return "revise_input"
	default:
		return "review_upstream_reason"
	}
}
