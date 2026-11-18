package extractionrisk

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

type KeyState struct {
	UserState
	APIKeyID    int64  `json:"api_key_id"`
	KeyName     string `json:"key_name"`
	AccountName string `json:"account_name"`
}

type PinAccount struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Status string `json:"status"`
}

func (m *Manager) ValidatePinTarget(ctx context.Context, id int64) error {
	var valid bool
	err := m.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM accounts WHERE id=$1 AND platform='openai' AND deleted_at IS NULL AND status='active')`, id).Scan(&valid)
	if err != nil {
		return Unavailable()
	}
	if !valid {
		return errors.New("selected pin account must be an active OpenAI account")
	}
	return nil
}

func (m *Manager) PinAccounts(ctx context.Context) ([]PinAccount, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT id,name,type,status FROM accounts WHERE platform='openai' AND deleted_at IS NULL ORDER BY id LIMIT 2000`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PinAccount{}
	for rows.Next() {
		var a PinAccount
		if err = rows.Scan(&a.ID, &a.Name, &a.Type, &a.Status); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (m *Manager) keyState(ctx context.Context, user, key int64) (UserState, error) {
	s, err := scanState(m.db.QueryRowContext(ctx, "SELECT "+stateColumns+" FROM extraction_risk_keys WHERE api_key_id=$1 AND user_id=$2", key, user))
	if errors.Is(err, sql.ErrNoRows) {
		return UserState{UserID: user}, nil
	}
	return s, err
}

func (m *Manager) Keys(ctx context.Context) ([]KeyState, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT r.api_key_id,r.user_id,r.generation,r.action,r.evidence,
		r.candidate_at,r.evaluated_at,r.released_until,r.updated_at,k.name,u.email,COALESCE(a.name,'')
		FROM extraction_risk_keys r JOIN api_keys k ON k.id=r.api_key_id AND k.user_id=r.user_id
		JOIN users u ON u.id=r.user_id
		LEFT JOIN accounts a ON a.id=(r.action->>'target_account_id')::bigint
		ORDER BY (r.action IS NOT NULL) DESC,r.updated_at DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []KeyState{}
	for rows.Next() {
		var item KeyState
		var action, evidence []byte
		if err = rows.Scan(&item.APIKeyID, &item.UserID, &item.Generation, &action, &evidence,
			&item.CandidateAt, &item.EvaluatedAt, &item.ReleasedUntil, &item.UpdatedAt,
			&item.KeyName, &item.Email, &item.AccountName); err != nil {
			return nil, err
		}
		item.UserState, err = decodeState(item.UserState, action, evidence)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// Only changes the expiry or releases a binding. Retargeting requires a fresh
// detection after release, so an administrator cannot migrate opaque history.
func (m *Manager) UpdatePin(ctx context.Context, key, actor, generation int64, minutes int, release bool, reason string) error {
	reason = strings.TrimSpace(reason)
	if key <= 0 || actor <= 0 || reason == "" || len(reason) > 200 || (!release && (minutes < 1 || minutes > 43200)) {
		return errors.New("invalid pin update")
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = lockKeyPin(ctx, tx, key); err != nil {
		return err
	}
	s, err := scanState(tx.QueryRowContext(ctx, "SELECT "+stateColumns+" FROM extraction_risk_keys WHERE api_key_id=$1 FOR UPDATE", key))
	if errors.Is(err, sql.ErrNoRows) {
		return &Denial{"pin_not_found", "Key binding not found", 404, 0}
	}
	if err != nil {
		return err
	}
	if s.Generation != generation || !s.Action.Pinning() {
		return &Denial{"pin_revision_conflict", "Binding changed; refresh before updating", 409, 0}
	}
	kind := "pin_extended"
	if release {
		s.Action = nil
		kind = "pin_released"
	} else {
		if !time.Now().Before(s.Action.ExpiresAt) {
			return &Denial{"pin_expired", "Expired bindings cannot be extended", 409, 0}
		}
		s.Action.ExpiresAt = time.Now().UTC().Add(time.Duration(minutes) * time.Minute)
	}
	_, err = tx.ExecContext(ctx, `UPDATE extraction_risk_keys SET action=$2::jsonb,generation=generation+1,candidate_at=NULL,evaluated_at=now(),released_until=now()+interval '1 hour',updated_at=now() WHERE api_key_id=$1`, key, encode(s.Action))
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO extraction_risk_events(user_id,actor_id,kind,policy_revision,details) VALUES($1,$2,$3,0,$4::jsonb)`, s.UserID, actor, kind, encode(map[string]any{"api_key_id": key, "reason": reason, "minutes": minutes, "generation": generation, "action": s.Action}))
	if err != nil {
		return err
	}
	return tx.Commit()
}

func lockKeyPin(ctx context.Context, tx *sql.Tx, key int64) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('extraction-key:' || $1::text,0))`, key)
	return err
}

// Serialize first dispatch with detector/admin writes, including the case where
// the key has no evidence row yet. Already dispatched streams keep their permit.
func (m *Manager) dispatchPinnedPolicy(ctx context.Context, p *Permit, account int64) error {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Unavailable()
	}
	defer tx.Rollback()
	var revision int64
	if err = tx.QueryRowContext(ctx, "SELECT revision FROM extraction_risk_policy WHERE id=1 FOR SHARE").Scan(&revision); err != nil {
		return Unavailable()
	}
	if revision != p.Policy.Revision {
		return &Denial{"extraction_policy_changed", "Request policy changed while queued; please retry", 503, 1}
	}
	if err = lockKeyPin(ctx, tx, p.APIKeyID); err != nil {
		return Unavailable()
	}
	s, err := scanState(tx.QueryRowContext(ctx, "SELECT "+stateColumns+" FROM extraction_risk_keys WHERE api_key_id=$1 AND user_id=$2", p.APIKeyID, p.UserID))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Unavailable()
	}
	actionID := ""
	if s.Action.InScope(p.GroupID, p.Features.Model) {
		actionID = s.Action.ID
	}
	if actionID != p.ActionID || (p.PinnedAccountID > 0 && s.Generation != p.PinGeneration) {
		return Limited("extraction_action_changed", 5)
	}
	result, err := tx.ExecContext(ctx, `UPDATE extraction_risk_admissions SET dispatched=true,account_id=$2 WHERE id=$1 AND finished_at IS NULL`, p.ID, account)
	if err != nil {
		return Unavailable()
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return Unavailable()
	}
	if err = tx.Commit(); err != nil {
		return Unavailable()
	}
	return nil
}
