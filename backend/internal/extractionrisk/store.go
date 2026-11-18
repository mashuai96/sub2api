package extractionrisk

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type UserState struct {
	UserID        int64      `json:"user_id"`
	Email         string     `json:"email"`
	Generation    int64      `json:"generation"`
	Action        *Action    `json:"action"`
	Evidence      Evidence   `json:"evidence"`
	CandidateAt   *time.Time `json:"candidate_at"`
	EvaluatedAt   *time.Time `json:"evaluated_at"`
	ReleasedUntil *time.Time `json:"released_until"`
	UpdatedAt     time.Time  `json:"updated_at"`
}
type Event struct {
	ID        int64           `json:"id"`
	UserID    *int64          `json:"user_id"`
	ActorID   *int64          `json:"actor_id"`
	Kind      string          `json:"kind"`
	Revision  int64           `json:"policy_revision"`
	Details   json.RawMessage `json:"details"`
	CreatedAt time.Time       `json:"created_at"`
}

func encode(v any) string { b, _ := json.Marshal(v); return string(b) }

func (m *Manager) Policy(ctx context.Context) (Policy, error) {
	p := DefaultPolicy()
	var raw []byte
	var revision int64
	err := m.db.QueryRowContext(ctx, "SELECT revision,config FROM extraction_risk_policy WHERE id=1").Scan(&revision, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(raw, &p); err != nil {
		return p, err
	}
	p.Revision = revision
	return p, p.Validate()
}

func (m *Manager) Save(ctx context.Context, p Policy, actor int64) (Policy, error) {
	if err := p.Validate(); err != nil {
		return p, err
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return p, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(741902,1)"); err != nil {
		return p, err
	}
	var revision int64
	err = tx.QueryRowContext(ctx, "SELECT revision FROM extraction_risk_policy WHERE id=1").Scan(&revision)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return p, err
	}
	if p.Revision != revision {
		return p, &Denial{"policy_revision_conflict", "Policy changed; refresh before saving", 409, 0}
	}
	p.Revision++
	_, err = tx.ExecContext(ctx, `INSERT INTO extraction_risk_policy(id,revision,config) VALUES(1,$1,$2::jsonb)
        ON CONFLICT(id) DO UPDATE SET revision=EXCLUDED.revision,config=EXCLUDED.config,updated_at=now()`, p.Revision, encode(p))
	if err != nil {
		return p, err
	}
	// Policy disable is a reversible global stop for this module. Actions stay
	// in storage, visible for review, instead of deleting administrator evidence.
	_, err = tx.ExecContext(ctx, `INSERT INTO extraction_risk_events(actor_id,kind,policy_revision,details) VALUES($1,'policy_saved',$2,$3::jsonb)`, actor, p.Revision, encode(p))
	if err != nil {
		return p, err
	}
	return p, tx.Commit()
}

type rowScanner interface{ Scan(...any) error }

func scanState(row rowScanner) (UserState, error) {
	s := UserState{}
	var action, evidence []byte
	err := row.Scan(&s.UserID, &s.Generation, &action, &evidence, &s.CandidateAt, &s.EvaluatedAt, &s.ReleasedUntil, &s.UpdatedAt)
	if err != nil {
		return s, err
	}
	return decodeState(s, action, evidence)
}

func decodeState(s UserState, action, evidence []byte) (UserState, error) {
	var err error
	if len(action) > 0 && string(action) != "null" {
		if err = json.Unmarshal(action, &s.Action); err != nil {
			return s, err
		}
	}
	if len(evidence) > 0 {
		err = json.Unmarshal(evidence, &s.Evidence)
	}
	if s.Action != nil {
		s.Action.Review = time.Now().After(s.Action.ExpiresAt)
	}
	return s, err
}

const stateColumns = "user_id,generation,action,evidence,candidate_at,evaluated_at,released_until,updated_at"

func (m *Manager) state(ctx context.Context, user int64) (UserState, error) {
	s, err := scanState(m.db.QueryRowContext(ctx, "SELECT "+stateColumns+" FROM extraction_risk_users WHERE user_id=$1", user))
	if errors.Is(err, sql.ErrNoRows) {
		return UserState{UserID: user}, nil
	}
	return s, err
}

func (m *Manager) Users(ctx context.Context) ([]UserState, error) {
	rows, err := m.db.QueryContext(ctx, "SELECT "+stateColumns+" FROM extraction_risk_users ORDER BY (action IS NOT NULL) DESC,updated_at DESC LIMIT 200")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserState{}
	for rows.Next() {
		s, err := scanState(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	// Avoid joining ent-generated user fields into the durable state schema.
	for i := range out {
		if err = m.db.QueryRowContext(ctx, "SELECT email FROM users WHERE id=$1", out[i].UserID).Scan(&out[i].Email); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	return out, nil
}
func (m *Manager) Events(ctx context.Context, before int64) ([]Event, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT id,user_id,actor_id,kind,policy_revision,details,created_at FROM extraction_risk_events WHERE ($1::bigint=0 OR id<$1) ORDER BY id DESC LIMIT 100`, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		e := Event{}
		if err = rows.Scan(&e.ID, &e.UserID, &e.ActorID, &e.Kind, &e.Revision, &e.Details, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (m *Manager) Release(ctx context.Context, user, actor, generation int64, reason string) error {
	if user <= 0 || len(reason) < 1 || len(reason) > 200 {
		return errors.New("release requires a user and reason")
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE extraction_risk_users SET action=NULL,generation=generation+1,candidate_at=NULL,evaluated_at=now(),released_until=now()+interval '1 hour',updated_at=now() WHERE user_id=$1 AND generation=$2`, user, generation)
	if err != nil {
		return err
	}
	n, _ := result.RowsAffected()
	if n != 1 {
		return &Denial{"action_revision_conflict", "Action changed; refresh before releasing", 409, 0}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO extraction_risk_events(user_id,actor_id,kind,policy_revision,details) VALUES($1,$2,'released',0,$3::jsonb)`, user, actor, encode(map[string]any{"reason": reason, "generation": generation, "detection_cooldown_minutes": 60}))
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Evaluation takes a row lock and verifies the policy revision. A stale request
// cannot reapply an action after a policy save or administrator release.
func (m *Manager) persistEvidence(ctx context.Context, p Policy, user int64, e Evidence) error {
	return m.persistSubjectEvidence(ctx, p, user, 0, 0, e)
}

func (m *Manager) persistSubjectEvidence(ctx context.Context, p Policy, user, key, account int64, e Evidence) error {
	table, column, subject := "extraction_risk_users", "user_id", user
	if p.Pinning() {
		if key <= 0 || account <= 0 {
			return errors.New("pin evidence requires authenticated key and dispatched account")
		}
		table, column, subject = "extraction_risk_keys", "api_key_id", key
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var revision int64
	err = tx.QueryRowContext(ctx, "SELECT revision FROM extraction_risk_policy WHERE id=1 FOR SHARE").Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) && p.Revision == 0 {
		revision = 0
	} else if err != nil {
		return err
	}
	if revision != p.Revision {
		return nil
	}
	if p.Pinning() {
		if err = lockKeyPin(ctx, tx, key); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO extraction_risk_keys(api_key_id,user_id)
			SELECT id,user_id FROM api_keys WHERE id=$1 AND user_id=$2 AND deleted_at IS NULL
			ON CONFLICT DO NOTHING`, key, user)
	} else {
		_, err = tx.ExecContext(ctx, "INSERT INTO extraction_risk_users(user_id) VALUES($1) ON CONFLICT DO NOTHING", user)
	}
	if err != nil {
		return err
	}
	s, err := scanState(tx.QueryRowContext(ctx, "SELECT "+stateColumns+" FROM "+table+" WHERE "+column+"=$1 FOR UPDATE", subject))
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if s.UserID != user {
		return errors.New("risk subject owner changed")
	}
	// Expiry never rotates the account or immediately reuses the old evidence.
	expired := s.Action.Pinning() && !now.Before(s.Action.ExpiresAt)
	if expired {
		until := now.Add(15 * time.Minute)
		s.Action, s.ReleasedUntil, s.CandidateAt = nil, &until, nil
		s.Generation++
	}
	sameRevision := s.Evidence.Revision == p.Revision
	if !expired && sameRevision && s.EvaluatedAt != nil && now.Sub(*s.EvaluatedAt) < time.Duration(p.EvaluationSeconds)*time.Second {
		return nil
	}
	kind := "observation"
	var candidate *time.Time
	e.MeasuredAt = now
	e.Revision = p.Revision
	if e.Matched {
		e.Evaluations = 1
		candidate = &now
		if sameRevision && s.CandidateAt != nil && s.Evidence.Matched && now.Sub(*s.CandidateAt) >= time.Duration(p.EvaluationSeconds)*time.Second && now.Sub(*s.CandidateAt) < 15*time.Minute {
			e.Evaluations = 2
			candidate = s.CandidateAt
		}
		kind = "candidate"
	}
	if e.Matched && e.Evaluations >= 2 && p.Mode == "enforce" && p.Action != "record" && s.Action == nil && (s.ReleasedUntil == nil || now.After(*s.ReleasedUntil)) {
		s.Generation++
		s.Action = &Action{ID: fmt.Sprintf("%d:%d", user, s.Generation), Revision: p.Revision, Kind: p.Action, GroupIDs: p.GroupIDs, Models: p.Models, Limits: p.Restricted, StartedAt: now, ExpiresAt: now.Add(time.Duration(p.DurationMinutes) * time.Minute)}
		if p.Isolation() {
			s.Action.TargetGroupID = p.TargetGroupID
		}
		if p.Pinning() {
			s.Action.ID = fmt.Sprintf("key:%d:%d", key, s.Generation)
			s.Action.APIKeyID, s.Action.TargetAccountID = key, account
			if p.PinMode == "selected" {
				s.Action.TargetAccountID = p.TargetAccountID
				s.Action.PinAllowCrossGroup = p.PinAllowCrossGroup
			}
		}
		kind = "action_created"
	}
	_, err = tx.ExecContext(ctx, `UPDATE `+table+` SET generation=$2,action=$3::jsonb,evidence=$4::jsonb,candidate_at=$5,evaluated_at=$6,released_until=$7,updated_at=now() WHERE `+column+`=$1`, subject, s.Generation, encode(s.Action), encode(e), candidate, now, s.ReleasedUntil)
	if err != nil {
		return err
	}
	// Ordinary volume observations remain in the current-state table; avoid one
	// audit row for every normal request or repeated identical candidate.
	if expired {
		kind = "pin_expired"
	}
	if expired || kind == "action_created" || (e.Matched && (!s.Evidence.Matched || e.Evaluations != s.Evidence.Evaluations)) {
		_, err = tx.ExecContext(ctx, `INSERT INTO extraction_risk_events(user_id,kind,policy_revision,details) VALUES($1,$2,$3,$4::jsonb)`, user, kind, p.Revision, encode(map[string]any{"evidence": e, "action": s.Action, "api_key_id": key}))
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
