package upstreamcontract

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

type Event struct {
	ID         int64     `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	RequestID  string    `json:"request_id"`
	GroupID    int64     `json:"group_id"`
	GroupName  string    `json:"group_name"`
	AccountID  int64     `json:"account_id"`
	Model      string    `json:"model"`
	Protocol   string    `json:"protocol"`
	Kind       string    `json:"kind"`
	Reason     string    `json:"reason"`
	HTTPStatus int       `json:"http_status"`
	Streaming  bool      `json:"streaming"`
}
type Filter struct {
	Start, End     time.Time
	GroupID        int64
	Kind           string
	Page, PageSize int
}
type Bucket struct {
	Key   string `json:"key"`
	Count int64  `json:"count"`
}
type Events struct {
	Items    []Event  `json:"items"`
	Total    int64    `json:"total"`
	Summary  []Bucket `json:"summary"`
	Reasons  []Bucket `json:"reasons"`
	Page     int      `json:"page"`
	PageSize int      `json:"page_size"`
	Health   Health   `json:"health"`
}

func validKind(s string) bool { return s == "rejection" || s == "refusal" || s == "probe" }
func ValidReason(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.') {
			return false
		}
	}
	return true
}
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) {
		return ""
	}
	for len(s) > n {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}

// Bounded in-flight writes do not delay streaming or create an unbounded queue.
// Ingestion failures are visible in the admin health indicator.
func (m *Manager) Record(e Event) {
	if m == nil {
		return
	}
	if m.db == nil {
		m.failed.Add(1)
		return
	}
	if e.GroupID <= 0 || !validKind(e.Kind) || !ValidReason(e.Reason) || e.RequestID == "" {
		m.dropped.Add(1)
		return
	}
	e.RequestID = clip(e.RequestID, 128)
	e.Model = clip(e.Model, 200)
	e.Protocol = clip(e.Protocol, 32)
	select {
	case m.active <- struct{}{}:
	default:
		m.dropped.Add(1)
		return
	}
	go func() {
		defer func() { <-m.active }()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, err := m.db.ExecContext(ctx, `INSERT INTO upstream_response_events(request_id,group_id,account_id,model,protocol,kind,reason,http_status,streaming)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(request_id,kind) DO NOTHING`, e.RequestID, e.GroupID, e.AccountID, e.Model, e.Protocol, e.Kind, e.Reason, e.HTTPStatus, e.Streaming)
		if err != nil {
			m.failed.Add(1)
		}
	}()
}

func (f Filter) Validate() error {
	if f.Start.IsZero() || !f.End.After(f.Start) || f.End.Sub(f.Start) > 30*24*time.Hour || f.End.After(time.Now().Add(time.Minute)) {
		return errors.New("select a past time window of at most 30 days")
	}
	if f.GroupID < 0 || (f.Kind != "" && !validKind(f.Kind)) || f.Page < 1 || f.Page > 1000 || f.PageSize < 1 || f.PageSize > 100 {
		return errors.New("invalid event filters or pagination")
	}
	return nil
}

// Group names are current labels joined to historical IDs. A deleted group
// keeps its ID in the event, without retaining sensitive account/key data.
func (m *Manager) List(ctx context.Context, f Filter) (Events, error) {
	out := Events{Items: []Event{}, Summary: []Bucket{}, Reasons: []Bucket{}, Page: f.Page, PageSize: f.PageSize}
	if err := f.Validate(); err != nil {
		return out, err
	}
	if m == nil || m.db == nil {
		return out, errors.New("event store unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	args := []any{f.Start, f.End}
	where := "e.created_at >= $1 AND e.created_at < $2"
	if f.GroupID > 0 {
		args = append(args, f.GroupID)
		where += fmt.Sprintf(" AND e.group_id=$%d", len(args))
	}
	if f.Kind != "" {
		args = append(args, f.Kind)
		where += fmt.Sprintf(" AND e.kind=$%d", len(args))
	}
	rows, err := tx.QueryContext(ctx, `SELECT e.kind,count(*) FROM upstream_response_events e WHERE `+where+` GROUP BY e.kind ORDER BY e.kind`, args...)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var b Bucket
		if err = rows.Scan(&b.Key, &b.Count); err != nil {
			rows.Close()
			return out, err
		}
		out.Total += b.Count
		out.Summary = append(out.Summary, b)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT e.reason,count(*) FROM upstream_response_events e WHERE `+where+` GROUP BY e.reason ORDER BY count(*) DESC,e.reason LIMIT 20`, args...)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var b Bucket
		if err = rows.Scan(&b.Key, &b.Count); err != nil {
			rows.Close()
			return out, err
		}
		out.Reasons = append(out.Reasons, b)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	query := `SELECT e.id,e.created_at,e.request_id,e.group_id,COALESCE(g.name,''),e.account_id,e.model,e.protocol,e.kind,e.reason,e.http_status,e.streaming
FROM upstream_response_events e LEFT JOIN groups g ON g.id=e.group_id WHERE ` + where + fmt.Sprintf(` ORDER BY e.created_at DESC,e.id DESC LIMIT $%d OFFSET $%d`, len(args)-1, len(args))
	rows, err = tx.QueryContext(ctx, query, args...)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var e Event
		if err = rows.Scan(&e.ID, &e.CreatedAt, &e.RequestID, &e.GroupID, &e.GroupName, &e.AccountID, &e.Model, &e.Protocol, &e.Kind, &e.Reason, &e.HTTPStatus, &e.Streaming); err != nil {
			rows.Close()
			return out, err
		}
		out.Items = append(out.Items, e)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	if err = tx.Commit(); err != nil {
		return out, err
	}
	out.Health = m.Health()
	return out, nil
}
