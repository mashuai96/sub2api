//go:build video_integration

package repository

import (
	"context"
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"sync"
	"testing"
	"time"
)

func TestCatalogueChangesPostgres(t *testing.T) {
	db := usageViewPostgresDB(t)
	ctx := context.Background()
	repo := &catalogueChangeRepository{db}
	_, err := db.Exec(`TRUNCATE catalogue_changes,catalogue_change_state,catalogue_change_reads RESTART IDENTITY`)
	require.NoError(t, err)
	var user int64
	require.NoError(t, db.QueryRow(`INSERT INTO users(email,password_hash) VALUES('catalogue-test@fixture.invalid','fixture') RETURNING id`).Scan(&user))
	t.Cleanup(func() {
		db.Exec(`TRUNCATE catalogue_changes,catalogue_change_state,catalogue_change_reads RESTART IDENTITY`)
		db.Exec(`DELETE FROM users WHERE id=$1`, user)
	})
	item := func(model string, private bool) service.CatalogueSnapshotItem {
		return service.CatalogueSnapshotItem{CatalogueItem: service.CatalogueItem{GroupID: 987654, GroupName: "Fixture", Model: model, Platform: "openai", Prices: map[string]service.CataloguePrice{"request": {Field: "request", Unit: "request", Value: 1}}}, Private: private}
	}
	data := []service.CatalogueSnapshotItem{item("video-a", false)}
	load := func(context.Context) ([]service.CatalogueSnapshotItem, error) { return data, nil }
	require.NoError(t, repo.Capture(ctx, 0, load))
	require.NoError(t, repo.Capture(ctx, 30*time.Second, func(context.Context) ([]service.CatalogueSnapshotItem, error) {
		t.Fatal("fresh baseline must not be recomputed on feed refresh")
		return nil, nil
	}))
	feed, err := repo.Feed(ctx, service.CatalogueAccess{}, "", 0, 30, 0)
	require.NoError(t, err)
	require.Empty(t, feed.Items)
	data = append(data, item("video-b", false), item("private", true))
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- repo.Capture(ctx, 0, load) }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	feed, err = repo.Feed(ctx, service.CatalogueAccess{}, "", 0, 30, 0)
	require.NoError(t, err)
	require.Len(t, feed.Items, 1)
	require.Equal(t, int64(1), feed.Counts["added"])
	restricted := service.CatalogueAccess{UserID: user, RestrictPublic: true}
	feed, err = repo.Feed(ctx, restricted, "", 0, 30, 0)
	require.NoError(t, err)
	require.Empty(t, feed.Items)
	require.Zero(t, feed.LatestID)
	restricted.AllowedGroups = []int64{987654}
	feed, err = repo.Feed(ctx, restricted, "", 0, 1, 99999)
	require.NoError(t, err)
	require.Len(t, feed.Items, 1)
	require.NotZero(t, feed.NextCursor)
	require.Equal(t, int64(2), feed.Unread["added"])
	second, err := repo.Feed(ctx, restricted, "", feed.NextCursor, 1, 0)
	require.NoError(t, err)
	require.Len(t, second.Items, 1)
	require.NotEqual(t, feed.Items[0].ID, second.Items[0].ID)
	require.NoError(t, repo.MarkRead(ctx, user, feed.LatestID))
	require.NoError(t, repo.MarkRead(ctx, user, 0))
	feed, err = repo.Feed(ctx, restricted, "", 0, 30, 0)
	require.NoError(t, err)
	require.Zero(t, feed.Unread["added"])
	restricted.Denied = map[int64][]string{987654: {"VIDEO-*"}}
	feed, err = repo.Feed(ctx, restricted, "", 0, 30, 0)
	require.NoError(t, err)
	require.Len(t, feed.Items, 1)
	require.Equal(t, "private", feed.Items[0].Model)
	// Publication deletion remains visible for former public models, but never for private ones.
	data = nil
	require.NoError(t, repo.Capture(ctx, 0, load))
	feed, err = repo.Feed(ctx, service.CatalogueAccess{}, "removed", 0, 30, 0)
	require.NoError(t, err)
	require.Len(t, feed.Items, 2)
}

func TestCataloguePriceVisibilityPostgres(t *testing.T) {
	db := usageViewPostgresDB(t)
	ctx := context.Background()
	repo := &catalogueChangeRepository{db}
	_, err := db.Exec(`TRUNCATE catalogue_changes,catalogue_change_state,catalogue_change_reads RESTART IDENTITY`)
	require.NoError(t, err)
	t.Cleanup(func() {
		db.Exec(`TRUNCATE catalogue_changes,catalogue_change_state,catalogue_change_reads RESTART IDENTITY`)
	})
	const group = 987655
	snapshot := []service.CatalogueSnapshotItem{
		{CatalogueItem: service.CatalogueItem{GroupID: group, Model: "text-fast-only", Platform: "openai", ModelKind: "text"}},
		{CatalogueItem: service.CatalogueItem{GroupID: group, Model: "legacy-text", Platform: "openai", Prices: map[string]service.CataloguePrice{"input/large": {Field: "input", Unit: "token", Value: 1}}}},
		{CatalogueItem: service.CatalogueItem{GroupID: group, Model: "custom-picture", Platform: "openai", ModelKind: "image"}},
		{CatalogueItem: service.CatalogueItem{GroupID: group, Model: "custom-movie", Platform: "openai", ModelKind: "video"}},
	}
	raw, err := json.Marshal(snapshot)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO catalogue_change_state(id,snapshot) VALUES(1,$1)`, raw)
	require.NoError(t, err)
	add := func(model, kind, modelKind, field string, private bool) int64 {
		t.Helper()
		e := service.CatalogueChange{GroupID: group, Model: model, Platform: "openai", Kind: kind, ModelKind: modelKind, Changes: []service.CataloguePriceChange{{Field: field, Unit: "token"}}}
		raw, err := json.Marshal(e)
		require.NoError(t, err)
		var id int64
		require.NoError(t, db.QueryRow(`INSERT INTO catalogue_changes(group_id,was_exclusive,model,kind,payload) VALUES($1,$2,$3,$4,$5) RETURNING id`, group, private, model, kind, raw).Scan(&id))
		return id
	}
	add("text-fast-only", "price", "", "fast", false)
	add("legacy-text", "price", "", "time_rate", false)
	add("removed-text", "price", "", "cache_read", false)
	add("new-text", "added", "text", "input", false)
	add("old-text", "removed", "text", "input", false)
	add("custom-picture", "price", "", "input", false)
	add("custom-movie", "price", "", "request", false)
	add("gpt-audio", "price", "audio", "input", false)
	add("private-media", "price", "video", "video", true)
	lastVisible := add("", "price", "group", "group_rate", false)
	add("new-text", "price", "text", "reasoning", false)
	feed, err := repo.Feed(ctx, service.CatalogueAccess{}, "price", 0, 1, 0)
	require.NoError(t, err)
	require.Equal(t, int64(4), feed.Counts["price"])
	require.Equal(t, int64(4), feed.Unread["price"])
	require.Equal(t, int64(1), feed.Counts["added"])
	require.Equal(t, int64(1), feed.Counts["removed"])
	require.Equal(t, lastVisible, feed.LatestID, "hidden text changes cannot light the unread badge")
	require.Len(t, feed.Items, 1)
	models := []string{feed.Items[0].Model}
	for feed.NextCursor != 0 {
		feed, err = repo.Feed(ctx, service.CatalogueAccess{}, "price", feed.NextCursor, 1, 0)
		require.NoError(t, err)
		require.Len(t, feed.Items, 1)
		models = append(models, feed.Items[0].Model)
	}
	require.Equal(t, []string{"", "gpt-audio", "custom-movie", "custom-picture"}, models)
	feed, err = repo.Feed(ctx, service.CatalogueAccess{}, "", 0, 100, lastVisible)
	require.NoError(t, err)
	require.Len(t, feed.Items, 6)
	require.Zero(t, feed.Unread["price"])
	feed, err = repo.Feed(ctx, service.CatalogueAccess{RestrictPublic: true, AllowedGroups: []int64{group}, Denied: map[int64][]string{group: {"CUSTOM-*"}}}, "price", 0, 100, 0)
	require.NoError(t, err)
	require.Equal(t, int64(3), feed.Counts["price"])
	var retained int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM catalogue_changes`).Scan(&retained))
	require.Equal(t, 11, retained, "display filtering never deletes event history")
}
