package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const imageContentTestID = "imgtask_0123456789abcdef0123456789abcdef"

func TestImageTaskContentReadsOwnedHTTPImageWithoutCredentialsOrWrites(t *testing.T) {
	var calls int
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "GET", r.Method)
		require.Equal(t, "http://objects.example/image.png?signature=fixture", r.URL.String())
		require.Empty(t, r.Header.Get("Authorization"))
		require.Empty(t, r.Header.Get("Cookie"))
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/octet-stream"}}, Body: io.NopCloser(bytes.NewReader(pngBytes)), Request: r}, nil
	})}
	store := &imageTaskMemoryStore{task: &ImageTaskRecord{ID: imageContentTestID, UserID: 1, APIKeyID: 2, Status: ImageTaskStatusCompleted, Result: json.RawMessage(`{"data":[{"url":"http://objects.example/image.png?signature=fixture"}]}`)}}
	before := *store.task
	svc := NewImageTaskServiceWithUploader(store, NewImageResultUploader(nil, "", 0, client), time.Hour, time.Minute)
	result, err := svc.Get(context.Background(), ImageTaskOwner{1, 2}, imageContentTestID)
	require.NoError(t, err)
	require.Equal(t, []string{"/v1/images/tasks/" + imageContentTestID + "/content/0"}, result.ImageContentPaths)
	for _, owner := range []ImageTaskOwner{{1, 3}, {2, 2}, {0, 0}} {
		_, _, err := svc.ReadImageContent(context.Background(), owner, imageContentTestID, 0)
		require.ErrorIs(t, err, ErrImageTaskNotFound)
	}
	require.Zero(t, calls)
	data, media, err := svc.ReadImageContent(context.Background(), ImageTaskOwner{1, 2}, imageContentTestID, 0)
	require.NoError(t, err)
	require.Equal(t, pngBytes, data)
	require.Equal(t, "image/png", media)
	require.Equal(t, 1, calls)
	require.Equal(t, before, *store.task)
	require.Zero(t, store.ttl)
}

func TestImageTaskContentRejectsUnsafeAbsentAndNonImageResults(t *testing.T) {
	for _, raw := range []string{"http://127.0.0.1/x", "http://169.254.169.254/x", "http://192.168.1.2/x", "file:///tmp/x", "javascript:alert(1)", "https://user:secret@public.example/x", "data:image/png;base64,xx", "//example.com/x"} {
		t.Run(raw, func(t *testing.T) { require.False(t, validImageTaskContentURL(raw)) })
	}
	for _, status := range []string{ImageTaskStatusProcessing, ImageTaskStatusFailed} {
		s := &imageTaskMemoryStore{task: &ImageTaskRecord{ID: imageContentTestID, UserID: 1, APIKeyID: 2, Status: status, Result: json.RawMessage(`{"data":[{"url":"http://objects.example/x"}]}`)}}
		svc := NewImageTaskService(s)
		_, _, err := svc.ReadImageContent(context.Background(), ImageTaskOwner{1, 2}, imageContentTestID, 0)
		require.ErrorIs(t, err, ErrImageTaskNotFound)
		require.Empty(t, imageTaskToPublic(s.task).ImageContentPaths)
	}
	store := &imageTaskMemoryStore{task: &ImageTaskRecord{ID: imageContentTestID, UserID: 1, APIKeyID: 2, Status: ImageTaskStatusCompleted, Result: json.RawMessage(`{"data":[{"url":"https://objects.example/x"}]}`)}}
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"image/png"}}, Body: io.NopCloser(bytes.NewBufferString("<html>not an image</html>")), Request: r}, nil
	})}
	svc := NewImageTaskServiceWithUploader(store, NewImageResultUploader(nil, "", 0, client), time.Hour, time.Minute)
	for _, index := range []int{-1, 1, 16} {
		_, _, err := svc.ReadImageContent(context.Background(), ImageTaskOwner{1, 2}, imageContentTestID, index)
		require.ErrorIs(t, err, ErrImageTaskNotFound)
	}
	_, _, err := svc.ReadImageContent(context.Background(), ImageTaskOwner{1, 2}, imageContentTestID, 0)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "objects.example")
}

func TestImageTaskContentRemainsReadableWithGenerationDisabled(t *testing.T) {
	// No resolver/storage state is required for a completed task. A private
	// destination is still refused before network access with the default client.
	store := &imageTaskMemoryStore{task: &ImageTaskRecord{ID: imageContentTestID, UserID: 1, APIKeyID: 2, Status: ImageTaskStatusCompleted, Result: json.RawMessage(`{"data":[{"url":"http://127.0.0.1/private"}]}`)}}
	svc := NewImageTaskServiceWithResolver(store, func() (*ImageResultUploader, bool) { return nil, false }, time.Hour, time.Minute)
	_, _, err := svc.ReadImageContent(context.Background(), ImageTaskOwner{1, 2}, imageContentTestID, 0)
	require.ErrorIs(t, err, ErrImageTaskNotFound)
	pub, err := svc.Get(context.Background(), ImageTaskOwner{1, 2}, imageContentTestID)
	require.NoError(t, err)
	require.Equal(t, ImageTaskStatusCompleted, pub.Status)
}
