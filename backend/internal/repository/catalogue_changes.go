package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type catalogueChangeRepository struct{ db *sql.DB }

func NewCatalogueChangeRepository(db *sql.DB) service.CatalogueChangeRepository {
	return &catalogueChangeRepository{db}
}
func (r *catalogueChangeRepository) Capture(ctx context.Context, minAge time.Duration, load func(context.Context) ([]service.CatalogueSnapshotItem, error)) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Serialise capture before loading, so an older request cannot overwrite a newer snapshot.
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(34419090)`); err != nil {
		return err
	}
	var raw []byte
	var fresh bool
	err = tx.QueryRowContext(ctx, `SELECT snapshot, checked_at > clock_timestamp() - ($1 * interval '1 millisecond') FROM catalogue_change_state WHERE id=1`, minAge.Milliseconds()).Scan(&raw, &fresh)
	initial := errors.Is(err, sql.ErrNoRows)
	if err != nil && !initial {
		return err
	}
	if !initial && minAge > 0 && fresh {
		return tx.Commit()
	}
	current, err := load(ctx)
	if err != nil {
		return err
	}
	if !initial {
		var previous []service.CatalogueSnapshotItem
		if err = json.Unmarshal(raw, &previous); err != nil {
			return err
		}
		for _, event := range service.DiffCatalogue(previous, current) {
			payload, e := json.Marshal(event)
			if e != nil {
				return e
			}
			if _, err = tx.ExecContext(ctx, `INSERT INTO catalogue_changes(group_id,was_exclusive,model,kind,payload) VALUES($1,$2,$3,$4,$5)`, event.GroupID, event.Private, event.Model, event.Kind, payload); err != nil {
				return err
			}
		}
	}
	raw, err = json.Marshal(current)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO catalogue_change_state(id,snapshot) VALUES(1,$1) ON CONFLICT(id) DO UPDATE SET snapshot=EXCLUDED.snapshot,checked_at=NOW()`, raw); err != nil {
		return err
	}
	return tx.Commit()
}

// Recheck current group privacy even for historical events. Soft-deleted groups
// remain joinable; former exclusive events never become public after deletion.
// Materialize the classification once per query, including snapshots written by
// the older slot. A single predicate controls rows, counts, unread and cursors.
// Event history is retained; only text-model price notifications are hidden.
const catalogueModelKinds = `WITH catalogue_model_kinds AS MATERIALIZED (
 SELECT COALESCE(jsonb_object_agg(
   concat_ws('/', item->>'group_id', item->>'platform', item->>'model'),
   COALESCE(NULLIF(item->>'model_kind',''), CASE
     WHEN EXISTS (SELECT 1 FROM jsonb_each(COALESCE(item->'prices','{}')) p WHERE p.value->>'field' IN ('input','output','cache_read','cache_write','cache_write_1h','input_factor','output_factor','cache_read_factor','cache_write_factor'))
      AND NOT EXISTS (SELECT 1 FROM jsonb_each(COALESCE(item->'prices','{}')) p WHERE p.value->>'field' IN ('image_output','video','video_factor','request'))
      AND lower(item->>'model') NOT LIKE ALL (ARRAY['%image%','%audio%','%realtime%','whisper%','tts-%'])
     THEN 'text' ELSE 'other' END)) FILTER (WHERE COALESCE(item->>'model','')<>''), '{}'::jsonb) AS kinds
 FROM catalogue_change_state s CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(s.snapshot)='array' THEN s.snapshot ELSE '[]'::jsonb END) item WHERE s.id=1
 ) `

const catalogueVisibility = ` FROM catalogue_changes e LEFT JOIN groups g ON g.id=e.group_id CROSS JOIN catalogue_model_kinds types
 WHERE ((NOT(e.was_exclusive OR COALESCE(g.is_exclusive,false)) AND NOT $2) OR e.group_id=ANY($1))
 AND (e.kind<>'price' OR e.model='' OR COALESCE(NULLIF(e.payload->>'model_kind',''),
   types.kinds ->> (e.group_id::text || '/' || COALESCE(e.payload->>'platform','') || '/' || e.model),
   CASE WHEN EXISTS (SELECT 1 FROM jsonb_array_elements(COALESCE(e.payload->'changes','[]')) p WHERE p->>'field' IN ('input','output','cache_read','cache_write','cache_write_1h','input_factor','output_factor','cache_read_factor','cache_write_factor'))
    AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements(COALESCE(e.payload->'changes','[]')) p WHERE p->>'field' IN ('image_output','video','video_factor','request'))
    AND lower(e.model) NOT LIKE ALL (ARRAY['%image%','%audio%','%realtime%','whisper%','tts-%'])
   THEN 'text' ELSE 'other' END) <> 'text')
 AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements_text(COALESCE($3::jsonb -> e.group_id::text,'[]'::jsonb)) d(pattern)
 WHERE lower(e.model)=lower(d.pattern) OR (right(d.pattern,1)='*' AND starts_with(lower(e.model),lower(left(d.pattern,-1)))))`

func (r *catalogueChangeRepository) Feed(ctx context.Context, a service.CatalogueAccess, kind string, before int64, limit int, read int64) (*service.CatalogueFeed, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	feed := &service.CatalogueFeed{Items: []service.CatalogueChange{}, Counts: map[string]int64{"added": 0, "removed": 0, "price": 0}, Unread: map[string]int64{"added": 0, "removed": 0, "price": 0}}
	if a.UserID > 0 {
		read = 0
		err = tx.QueryRowContext(ctx, `SELECT through_id FROM catalogue_change_reads WHERE user_id=$1`, a.UserID).Scan(&read)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	if read < 0 {
		read = 0
	}
	feed.ReadThrough = read
	var checked sql.NullTime
	if err = tx.QueryRowContext(ctx, `SELECT checked_at FROM catalogue_change_state WHERE id=1`).Scan(&checked); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if checked.Valid {
		feed.CheckedAt = &checked.Time
	}
	denied, err := json.Marshal(a.Denied)
	if err != nil {
		return nil, err
	}
	args := []any{pq.Array(a.AllowedGroups), a.RestrictPublic, denied, read}
	rows, err := tx.QueryContext(ctx, catalogueModelKinds+`SELECT e.kind,count(*),count(*) FILTER(WHERE e.id>$4),max(e.id)`+catalogueVisibility+` GROUP BY e.kind`, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k string
		var count, unread, latest int64
		if err = rows.Scan(&k, &count, &unread, &latest); err != nil {
			rows.Close()
			return nil, err
		}
		feed.Counts[k] = count
		feed.Unread[k] = unread
		if latest > feed.LatestID {
			feed.LatestID = latest
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if limit < 1 || limit > 100 {
		limit = 30
	}
	args = append(args, kind, before, limit+1)
	rows, err = tx.QueryContext(ctx, catalogueModelKinds+`SELECT e.id,e.payload,e.created_at`+catalogueVisibility+` AND ($4>=0) AND ($5='' OR e.kind=$5) AND ($6=0 OR e.id<$6) ORDER BY e.id DESC LIMIT $7`, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var event service.CatalogueChange
		var raw []byte
		var id int64
		var at sql.NullTime
		if err = rows.Scan(&id, &raw, &at); err != nil {
			rows.Close()
			return nil, err
		}
		if err = json.Unmarshal(raw, &event); err != nil {
			rows.Close()
			return nil, err
		}
		event.ID = id
		event.CreatedAt = at.Time
		feed.Items = append(feed.Items, event)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(feed.Items) > limit {
		feed.Items = feed.Items[:limit]
		feed.NextCursor = feed.Items[limit-1].ID
	}
	return feed, tx.Commit()
}
func (r *catalogueChangeRepository) MarkRead(ctx context.Context, user, through int64) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO catalogue_change_reads(user_id,through_id) SELECT id,$2 FROM users WHERE id=$1 AND deleted_at IS NULL ON CONFLICT(user_id) DO UPDATE SET through_id=GREATEST(catalogue_change_reads.through_id,EXCLUDED.through_id)`, user, through)
	return err
}
