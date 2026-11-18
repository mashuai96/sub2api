//go:build video_integration

package repository

import (
	"context"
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
