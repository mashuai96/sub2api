package extractionrisk

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type Manager struct {
	db    *sql.DB
	redis redis.UniversalClient
}

func New(db *sql.DB, rdb redis.UniversalClient) *Manager { return &Manager{db: db, redis: rdb} }

type Permit struct {
	ID                 string
	UserID             int64
	APIKeyID           int64
	PinnedAccountID    int64
	PinAllowCrossGroup bool
	PinGeneration      int64
	GroupID            int64
	TargetGroupID      int64
	ProtectedGroupIDs  []int64
	ActionID           string
	Policy             Policy
	Features           Features
	ReservedOutput     int64
	NativeWS           bool
	StartedAt          time.Time
	manager            *Manager
	mu                 sync.Mutex
	dispatched         bool
	finished           bool
	outputKnown        bool
	output             int
	success            bool
	accountID          int64
}

func (m *Manager) Begin(ctx context.Context, user, group int64, body []byte, keyIDs ...int64) (*Permit, error) {
	if m == nil {
		return nil, nil
	}
	p, err := m.Policy(ctx)
	if err != nil {
		return nil, Unavailable()
	}
	f := Extract(body)
	if p.Mode == "off" || !p.InScope(group, f.Model) || p.Exempt(user, time.Now()) {
		return nil, nil
	}
	key := int64(0)
	if len(keyIDs) > 0 {
		key = keyIDs[0]
	}
	if p.Pinning() && key <= 0 {
		return nil, Unavailable()
	}
	permit := &Permit{ID: uuid.NewString(), UserID: user, APIKeyID: key, GroupID: group, Policy: p, Features: f, manager: m, StartedAt: time.Now()}
	if p.Mode == "observe" {
		return permit, nil
	}
	var state UserState
	if p.Pinning() {
		state, err = m.keyState(ctx, user, key)
	} else {
		state, err = m.state(ctx, user)
	}
	if err != nil {
		return nil, Unavailable()
	}
	limits := p.Baseline
	if state.Action.InScope(group, f.Model) {
		a := state.Action
		permit.ActionID = a.ID
		if a.Kind == "reject" {
			return nil, Limited("extraction_temporarily_rejected", max(30, int(time.Until(a.ExpiresAt).Seconds())))
		}
		if a.Kind == "limit" || a.Kind == "isolate_limit" || a.Kind == "pin_limit" {
			limits = tighter(limits, a.Limits)
		}
		if a.Pinning() {
			if a.TargetAccountID <= 0 || a.APIKeyID != key {
				return nil, Unavailable()
			}
			permit.PinnedAccountID, permit.PinGeneration = a.TargetAccountID, state.Generation
			permit.PinAllowCrossGroup = a.PinAllowCrossGroup
		}
		if a.Kind == "isolate" || a.Kind == "isolate_limit" {
			permit.TargetGroupID = a.TargetGroupID
			permit.ProtectedGroupIDs = append([]int64(nil), a.GroupIDs...)
			if f.Opaque {
				return nil, &Denial{"extraction_context_migration_required", "This continuation is bound to its previous account; submit a new request with complete portable history or contact the administrator", 409, 0}
			}
		}
	}
	if err = m.reserve(ctx, permit, limits); err != nil {
		var denial *Denial
		if errors.As(err, &denial) {
			return nil, denial
		}
		return nil, Unavailable()
	}
	return permit, nil
}

// Recheck before queued dispatch. A changed action must be admitted afresh;
// already dispatched streams continue using their immutable routing snapshot.
func (p *Permit) Check(ctx context.Context) error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.dispatched {
		return nil
	}
	if p.Policy.Mode != "enforce" {
		return nil
	}
	latest, err := p.manager.Policy(ctx)
	if err != nil {
		return Unavailable()
	}
	if latest.Revision != p.Policy.Revision {
		return &Denial{"extraction_policy_changed", "Request policy changed while queued; please retry", 503, 1}
	}
	if p.Policy.Mode != "enforce" {
		return nil
	}
	var state UserState
	if p.Policy.Pinning() {
		state, err = p.manager.keyState(ctx, p.UserID, p.APIKeyID)
	} else {
		state, err = p.manager.state(ctx, p.UserID)
	}
	if err != nil {
		return Unavailable()
	}
	actionID := ""
	if state.Action.InScope(p.GroupID, p.Features.Model) {
		actionID = state.Action.ID
	}
	if actionID != p.ActionID || (p.PinnedAccountID > 0 && state.Generation != p.PinGeneration) {
		return Limited("extraction_action_changed", 5)
	}
	return nil
}

func (p *Permit) Dispatch(ctx context.Context, account int64) error {
	if p == nil {
		return nil
	}
	if err := p.Check(ctx); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.PinnedAccountID > 0 && account != p.PinnedAccountID {
		return &Denial{"extraction_pin_account_mismatch", "Pinned account is unavailable; cross-account fallback is disabled", 503, 30}
	}
	p.accountID = account
	if p.dispatched {
		return nil
	}
	if p.Policy.Mode == "enforce" && p.Policy.Pinning() {
		if err := p.manager.dispatchPinnedPolicy(ctx, p, account); err != nil {
			return err
		}
	} else if p.Policy.Mode == "enforce" {
		result, err := p.manager.db.ExecContext(ctx, `UPDATE extraction_risk_admissions SET dispatched=true,account_id=$2 WHERE id=$1 AND finished_at IS NULL`, p.ID, account)
		if err != nil {
			return Unavailable()
		}
		n, _ := result.RowsAffected()
		if n != 1 {
			return Unavailable()
		}
	}
	p.dispatched = true
	return nil
}

func (p *Permit) Usage(output int, known, success bool) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.output = max(0, output)
	p.outputKnown = known
	p.success = success
}

func (p *Permit) Finish() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.finished {
		return
	}
	p.finished = true
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if p.Policy.Mode == "enforce" {
		var output any
		outcome := "usage_unknown"
		if !p.dispatched {
			output = int64(0)
			outcome = "not_forwarded"
		} else if p.outputKnown {
			output = p.output
			outcome = "completed"
		}
		if _, err := p.manager.db.ExecContext(ctx, `UPDATE extraction_risk_admissions SET finished_at=now(),used_output=$2,outcome=$3 WHERE id=$1 AND finished_at IS NULL`, p.ID, output, outcome); err != nil {
			slog.Error("extraction reservation reconciliation failed", "user_id", p.UserID, "admission_id", p.ID)
		}
	}
	// Only successful generations are detector evidence. Failed retries still
	// consumed admission/RPM, but are not inferred to be new independent tasks.
	if p.success {
		f := p.Features
		f.Output = p.output
		f.OutputKnown = p.outputKnown
		if err := p.manager.observeSubject(ctx, p.Policy, p.UserID, p.APIKeyID, p.accountID, p.ID, f, p.StartedAt); err != nil {
			slog.Warn("extraction evidence unavailable", "user_id", p.UserID)
		}
	}
}

func (m *Manager) Health(ctx context.Context) map[string]bool {
	result := map[string]bool{"database": m.db.PingContext(ctx) == nil, "evidence": false}
	if m.redis != nil {
		result["evidence"] = m.redis.Ping(ctx).Err() == nil
	}
	return result
}

// A connection carries a synchronized per-turn slot. No client-supplied request
// ID is used for admissions and no mutex is held during forwarding.
type Slot struct {
	mu     sync.RWMutex
	permit *Permit
}
type reporterKey struct{}

func WithDenialReporter(ctx context.Context, report func(error)) context.Context {
	return context.WithValue(ctx, reporterKey{}, report)
}
func ReportDenial(ctx context.Context, err error) {
	if report, ok := ctx.Value(reporterKey{}).(func(error)); ok {
		report(err)
	}
}

type slotKey struct{}

func WithSlot(ctx context.Context, slot *Slot) context.Context {
	return context.WithValue(ctx, slotKey{}, slot)
}
func FromContext(ctx context.Context) *Permit {
	if ctx == nil {
		return nil
	}
	slot, _ := ctx.Value(slotKey{}).(*Slot)
	if slot == nil {
		return nil
	}
	slot.mu.RLock()
	defer slot.mu.RUnlock()
	return slot.permit
}
func (s *Slot) Set(p *Permit) { s.mu.Lock(); s.permit = p; s.mu.Unlock() }
func (s *Slot) Finish()       { s.mu.Lock(); p := s.permit; s.permit = nil; s.mu.Unlock(); p.Finish() }
