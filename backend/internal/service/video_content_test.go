package service

import (
	"context"
	"encoding/json"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type contentTestStore struct {
	auditVideoStorage
	reads          int
	key, byteRange string
}

func TestVideoAdminPreviewOnlySignsAvailableContent(t *testing.T) {
	key := "video/vidtask_preview.mp4"
	now := time.Now()
	task := &VideoTask{TaskID: "vidtask_preview", Status: VideoTaskSucceeded, StorageKey: &key, ExpiresAt: now.Add(2 * time.Minute),
		Result: []byte(`{"url":"https://upstream.invalid/private?secret=value"}`), RequestPayload: []byte(`{"prompt":"private prompt"}`)}
	repo := &auditVideoRepo{tasks: map[string]*VideoTask{task.TaskID: task}}
	store := &contentTestStore{}
	cfg := &config.Config{}
	cfg.JWT.Secret = strings.Repeat("s", 32)
	s := NewVideoTaskService(repo, nil, nil, nil, NewVideoResultUploader(store, "video/", 100, nil), nil, cfg)
	preview, err := s.AdminPreview(context.Background(), task.TaskID)
	require.NoError(t, err)
	require.Equal(t, "available", preview.Status)
	require.Equal(t, task.ExpiresAt.Unix(), preview.ExpiresAt)
	require.Contains(t, preview.URL, "/api/video-content/"+task.TaskID+"?")
	encoded, err := json.Marshal(preview)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "upstream.invalid")
	require.NotContains(t, string(encoded), "private prompt")
	require.NotContains(t, string(encoded), key)
	for _, tc := range []struct {
		name   string
		change func(*VideoTask)
		want   string
	}{
		{"expired", func(t *VideoTask) { t.ExpiresAt = now.Add(-time.Second) }, "expired"},
		{"deleted", func(t *VideoTask) { t.StorageDeletedAt = &now }, "expired"},
		{"processing", func(t *VideoTask) { t.Status = VideoTaskProcessing }, "pending"},
		{"queued", func(t *VideoTask) { t.Status = VideoTaskQueued }, "pending"},
		{"settling", func(t *VideoTask) { t.PendingSettlement = &VideoPendingSettlement{} }, "pending"},
		{"failed", func(t *VideoTask) { t.Status = VideoTaskFailed }, "unavailable"},
		{"no_file", func(t *VideoTask) { t.StorageKey = nil }, "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := *task
			tc.change(&copy)
			repo.tasks[task.TaskID] = &copy
			got, err := s.AdminPreview(context.Background(), task.TaskID)
			require.NoError(t, err)
			require.Equal(t, tc.want, got.Status)
			require.Empty(t, got.URL)
			require.Zero(t, got.ExpiresAt)
		})
	}
	_, err = s.AdminPreview(context.Background(), "../private")
	require.ErrorIs(t, err, ErrVideoTaskNotFound)
	_, err = s.AdminPreview(context.Background(), "vidtask_missing")
	require.Error(t, err)
	require.Zero(t, store.reads, "opening a preview must not eagerly download video bodies")
}

func (s *contentTestStore) OpenVideo(_ context.Context, key, byteRange string) (*VideoContent, error) {
	s.reads++
	s.key, s.byteRange = key, byteRange
	return &VideoContent{Body: io.NopCloser(strings.NewReader("video")), Length: 5, ContentType: "video/mp4"}, nil
}

func TestVideoContentSignedDeliveryAndRevocation(t *testing.T) {
	ctx := context.Background()
	key := "video/vidtask_test.mp4"
	task := &VideoTask{TaskID: "vidtask_test", UserID: 1, APIKeyID: 2, Status: VideoTaskSucceeded, StorageKey: &key, ExpiresAt: time.Now().Add(time.Hour), Result: []byte(`{"url":"http://storage.localhost:19092/private"}`)}
	repo := &auditVideoRepo{tasks: map[string]*VideoTask{task.TaskID: task}}
	store := &contentTestStore{}
	cfg := &config.Config{}
	cfg.JWT.Secret = strings.Repeat("s", 32)
	s := NewVideoTaskService(repo, nil, nil, nil, NewVideoResultUploader(store, "video/", 100, nil), nil, cfg)
	link, err := s.PresignByStorageKey(ctx, key)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(link, "/api/video-content/vidtask_test?"))
	require.NotContains(t, link, "storage.localhost")
	u, err := url.Parse(link)
	require.NoError(t, err)
	q := u.Query()
	read := func(id, expiry, sig, byteRange string) error {
		content, err := s.OpenSignedContent(ctx, id, expiry, sig, byteRange)
		if content != nil {
			_ = content.Body.Close()
		}
		return err
	}
	require.NoError(t, read(task.TaskID, q.Get("expires"), q.Get("signature"), "bytes=0-3"))
	require.Equal(t, key, store.key)
	require.Equal(t, "bytes=0-3", store.byteRange)
	require.ErrorIs(t, read(task.TaskID, q.Get("expires"), q.Get("signature"), "bytes=0-3,5-7"), ErrVideoContentRange)
	for _, c := range [][3]string{
		{task.TaskID, "1", q.Get("signature")}, {task.TaskID, q.Get("expires"), "bad"},
		{"vidtask_other", q.Get("expires"), q.Get("signature")}, {"../secret", q.Get("expires"), q.Get("signature")},
	} {
		require.ErrorIs(t, read(c[0], c[1], c[2], ""), ErrVideoTaskNotFound)
	}
	require.Equal(t, 1, store.reads)
	_, err = s.DownloadURL(ctx, VideoTaskOwner{UserID: 3, APIKeyID: 4}, task.TaskID)
	require.Error(t, err)
	_, err = s.PresignByStorageKey(ctx, "other/vidtask_test.mp4")
	require.ErrorIs(t, err, ErrVideoTaskNotFound)
	require.NotContains(t, s.View(task).Video.URL, "storage.localhost")
	now := time.Now()
	task.StorageDeletedAt = &now
	require.ErrorIs(t, read(task.TaskID, q.Get("expires"), q.Get("signature"), ""), ErrVideoTaskNotFound)
	task.StorageDeletedAt = nil
	task.Status = VideoTaskProcessing
	require.ErrorIs(t, read(task.TaskID, q.Get("expires"), q.Get("signature"), ""), ErrVideoTaskNotFound)
	task.Status = VideoTaskSucceeded
	task.ExpiresAt = time.Now().Add(-time.Minute)
	require.ErrorIs(t, read(task.TaskID, q.Get("expires"), q.Get("signature"), ""), ErrVideoTaskNotFound)
	require.Equal(t, 1, store.reads)
}
