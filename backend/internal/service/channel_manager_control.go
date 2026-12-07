package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/google/uuid"
)

var ErrChannelControlConflict = errors.New("channel manager ownership or account configuration changed")
var ErrChannelControlBlocked = errors.New("channel manager operation is not permitted")

// This projection deliberately excludes credentials and customer request data.
type ChannelControlAccount struct {
	ID               int64      `json:"id"`
	Name             string     `json:"name"`
	Platform         string     `json:"platform"`
	Type             string     `json:"type"`
	Status           string     `json:"status"`
	Revision         int64      `json:"revision"`
	Priority         int        `json:"priority"`
	Concurrency      int        `json:"concurrency"`
	Schedulable      bool       `json:"schedulable"`
	Eligible         bool       `json:"eligible"`
	ExternalControl  bool       `json:"external_control"`
	Groups           []int64    `json:"groups"`
	Domain           string     `json:"domain"`
	Owner            string     `json:"owner"`
	Mode             string     `json:"mode"`
	ExpectedRevision int64      `json:"expected_revision"`
	BaselinePriority int        `json:"baseline_priority"`
	LeaseUntil       *time.Time `json:"lease_until"`
	LastAdjustedAt   *time.Time `json:"last_adjusted_at"`
}

type ChannelControlCommand struct {
	OperationID      string     `json:"operation_id"`
	Owner            string     `json:"owner"`
	AccountID        int64      `json:"account_id"`
	ExpectedRevision int64      `json:"expected_revision"`
	Action           string     `json:"action"`
	Mode             string     `json:"mode,omitempty"`
	Priority         *int       `json:"priority,omitempty"`
	Concurrency      *int       `json:"concurrency,omitempty"`
	Schedulable      *bool      `json:"schedulable,omitempty"`
	ObservedAt       *time.Time `json:"observed_at,omitempty"`
	EvidenceDigest   string     `json:"evidence_digest,omitempty"`
	FallbackIDs      []int64    `json:"fallback_ids,omitempty"`
}

type ChannelControlCreate struct {
	OperationID   string `json:"operation_id"`
	Owner         string `json:"owner"`
	Name          string `json:"name"`
	Platform      string `json:"platform"`
	BaseURL       string `json:"base_url"`
	APIKey        string `json:"api_key"`
	ProviderID    int64  `json:"provider_id,omitempty"`
	ProviderKeyID string `json:"provider_key_id,omitempty"`
	GroupID       int64  `json:"group_id"`
	Priority      int    `json:"priority"`
	Concurrency   int    `json:"concurrency"`
}

type ChannelControlRepository interface {
	ChannelControlList(context.Context) ([]ChannelControlAccount, error)
	ChannelControlApply(context.Context, ChannelControlCommand, int64) (ChannelControlAccount, error)
	ChannelControlReceipt(context.Context, string, string) (ChannelControlAccount, error)
}

func (s *adminServiceImpl) ChannelControlRepository() (ChannelControlRepository, error) {
	r, ok := s.accountRepo.(ChannelControlRepository)
	if !ok {
		return nil, ErrChannelControlBlocked
	}
	return r, nil
}

func ValidChannelControlID(v string) bool {
	id, err := uuid.Parse(v)
	return err == nil && id != uuid.Nil && id.String() == v
}

func ValidateChannelControlCommand(c ChannelControlCommand) error {
	if !ValidChannelControlID(c.OperationID) || !ValidChannelControlID(c.Owner) || c.AccountID < 1 || c.ExpectedRevision < 1 {
		return ErrChannelControlBlocked
	}
	switch c.Action {
	case "bind", "mode":
		if c.Mode != "manual" && c.Mode != "auto" {
			return ErrChannelControlBlocked
		}
	case "lease", "release", "restore", "update", "adaptive":
	default:
		return ErrChannelControlBlocked
	}
	if c.Priority != nil && (*c.Priority < 0 || *c.Priority > 1000000) {
		return ErrChannelControlBlocked
	}
	if c.Concurrency != nil && (*c.Concurrency < 1 || *c.Concurrency > 10000) {
		return ErrChannelControlBlocked
	}
	if c.Action != "update" && c.Action != "adaptive" && (c.Priority != nil || c.Concurrency != nil || c.Schedulable != nil) {
		return ErrChannelControlBlocked
	}
	if c.Action == "adaptive" && (c.Priority == nil || c.Concurrency != nil || c.Schedulable != nil || c.ObservedAt == nil || len(c.EvidenceDigest) != 64 || len(c.FallbackIDs) > 20) {
		return ErrChannelControlBlocked
	}
	return nil
}

// Creation joins the ordinary account validation, group binding and cache outbox
// in one transaction. It never starts an inference probe or imports OAuth secrets.
func (s *adminServiceImpl) CreateChannelControlAccount(ctx context.Context, in ChannelControlCreate, credentials, extra map[string]any, actor int64) (int64, error) {
	if !ValidChannelControlID(in.OperationID) || !ValidChannelControlID(in.Owner) || strings.TrimSpace(in.Name) == "" || len(in.Name) > 100 || in.GroupID < 1 || in.Priority < 0 || in.Priority > 1000000 || in.Concurrency < 1 || in.Concurrency > 10000 || s.entClient == nil {
		return 0, ErrChannelControlBlocked
	}
	// Import only API-key channels; OAuth login remains in the main site's flow.
	switch in.Platform {
	case "openai", "anthropic", "gemini", "deepseek", "qwen", "grok", "mistral":
	default:
		return 0, ErrChannelControlBlocked
	}
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	ctx = dbent.NewTxContext(ctx, tx)
	if _, err = tx.Client().ExecContext(ctx, `SET LOCAL statement_timeout='8s'; SET LOCAL lock_timeout='2s'`); err != nil {
		return 0, err
	}
	if _, err = tx.Client().ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "channel-create:"+in.OperationID); err != nil {
		return 0, err
	}
	raw, _ := json.Marshal(in)
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	rows, err := tx.Client().QueryContext(ctx, `SELECT owner::text,request_hash,account_id FROM channel_manager_commands WHERE operation_id=$1`, in.OperationID)
	if err != nil {
		return 0, err
	}
	var oldOwner, oldHash string
	var oldID int64
	if rows.Next() {
		err = rows.Scan(&oldOwner, &oldHash, &oldID)
	} else {
		err = sql.ErrNoRows
	}
	rowErr := rows.Err()
	rows.Close()
	if rowErr != nil {
		return 0, rowErr
	}
	if err == nil {
		if oldOwner != in.Owner || oldHash != hash {
			return 0, ErrChannelControlConflict
		}
		return oldID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	account, err := s.CreateAccount(ctx, &CreateAccountInput{Name: in.Name, Platform: in.Platform, Type: AccountTypeAPIKey, Credentials: credentials, Extra: extra, GroupIDs: []int64{in.GroupID}, Priority: in.Priority, Concurrency: in.Concurrency, SkipDefaultGroupBind: true})
	if err != nil {
		return 0, err
	}
	if err = s.accountRepo.SetSchedulable(ctx, account.ID, false); err != nil {
		return 0, err
	}
	_, err = tx.Client().ExecContext(ctx, `INSERT INTO channel_manager_controls(account_id,owner,mode,expected_revision,baseline_priority) SELECT id,$2,'manual',ai_ops_revision,priority FROM accounts WHERE id=$1`, account.ID, in.Owner)
	if err != nil {
		return 0, err
	}
	receipt, _ := json.Marshal(map[string]any{"id": account.ID})
	_, err = tx.Client().ExecContext(ctx, `INSERT INTO channel_manager_commands(operation_id,owner,account_id,action,request_hash,result,actor_id) VALUES($1,$2,$3,'create',$4,$5,$6)`, in.OperationID, in.Owner, account.ID, hash, string(receipt), actor)
	if err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return account.ID, nil
}
