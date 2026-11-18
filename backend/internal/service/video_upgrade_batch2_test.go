package service

import (
	"context"
	"errors"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type queuedVideoTestRepo struct {
	*auditVideoRepo
	VideoTaskOperationsRepository
}

func TestVideoGrokProtocolRequiresGrokAccount(t *testing.T) {
	a := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"video_protocol": VideoProtocolGrok, "base_url": "https://fixture.invalid", "api_key": "synthetic"}}
	require.ErrorContains(t, ValidateVideoAccountConfiguration(a), "Grok platform")
	require.False(t, a.SupportsVideoGeneration())
	a.Platform = PlatformGrok
	require.NoError(t, ValidateVideoAccountConfiguration(a))
	require.True(t, a.SupportsVideoGeneration())
}

func TestVideoAccountFingerprintIgnoresObservationsNotCredentials(t *testing.T) {
	a := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "synthetic"}}
	before, err := VideoAccountFingerprint(a)
	require.NoError(t, err)
	a.UpdatedAt = time.Now()
	a.Priority = 1100
	a.Extra = map[string]any{"probe": true}
	after, err := VideoAccountFingerprint(a)
	require.NoError(t, err)
	require.Equal(t, before, after)
	a.Credentials["api_key"] = "changed"
	after, err = VideoAccountFingerprint(a)
	require.NoError(t, err)
	require.NotEqual(t, before, after)
}

func TestVideoQueuedGetIsReadOnlyAndChecksOwner(t *testing.T) {
	s, repo, _, _ := auditVideoFixture(t)
	s.repo = &queuedVideoTestRepo{auditVideoRepo: repo}
	s.accounts = nil
	s.upstream = nil
	s.billing = nil
	s.uploader = nil
	out, err := s.Get(context.Background(), VideoTaskOwner{UserID: 1, APIKeyID: 1}, "vidtask_audit")
	require.NoError(t, err)
	require.Nil(t, out.Settlement)
	require.Equal(t, "in_progress", out.View.Status)
	require.Nil(t, repo.tasks["vidtask_audit"].BillingClaimedAt)
	_, err = s.Get(context.Background(), VideoTaskOwner{UserID: 1, APIKeyID: 2}, "vidtask_audit")
	require.ErrorIs(t, err, ErrVideoTaskNotFound)
}

type streamVideoTestStore struct {
	read int64
	path string
	fail bool
}

func (s *streamVideoTestStore) Save(context.Context, string, string, []byte) (string, error) {
	panic("large videos must use SaveReader")
}
func (s *streamVideoTestStore) SaveReader(_ context.Context, _ string, _ string, r io.ReadSeeker, size int64) (string, error) {
	s.path = r.(*os.File).Name()
	s.read, _ = io.Copy(io.Discard, r)
	if s.read != size {
		return "", errors.New("size mismatch")
	}
	if s.fail {
		return "", errors.New("synthetic s3 outage")
	}
	return "https://storage.invalid/video.mp4", nil
}

type zeroVideoReader struct{}

func (zeroVideoReader) Read(b []byte) (int, error) { clear(b); return len(b), nil }

func TestVideoLargeTransferUsesFileAndCleansEveryPath(t *testing.T) {
	for _, failure := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "upload_failure"}[failure], func(t *testing.T) {
			temp := t.TempDir()
			t.Setenv("TMPDIR", temp)
			header := "\x00\x00\x00\x18ftypisom\x00\x00\x00\x00isommp42"
			size := int64(12<<20) + int64(len(header))
			storage := &streamVideoTestStore{fail: failure}
			client := &http.Client{Transport: auditVideoTransport(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: http.Header{}, ContentLength: size, Body: io.NopCloser(io.MultiReader(strings.NewReader(header), io.LimitReader(zeroVideoReader{}, 12<<20)))}, nil
			})}
			uploader := NewVideoResultUploader(storage, "video/", 20<<20, client)
			result, err := uploader.Upload(context.Background(), "task", "https://cdn.invalid/file")
			if failure {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, size, result.SizeBytes)
			}
			require.Equal(t, size, storage.read)
			_, err = os.Stat(storage.path)
			require.True(t, os.IsNotExist(err))
			paths, err := filepath.Glob(filepath.Join(temp, "sub-ms-video-*.tmp"))
			require.NoError(t, err)
			require.Empty(t, paths)
		})
	}
}

func TestVideoOversizeChunkedTransferCleansTemp(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	client := &http.Client{Transport: auditVideoTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, ContentLength: -1, Body: io.NopCloser(io.LimitReader(zeroVideoReader{}, 4096))}, nil
	})}
	_, err := NewVideoResultUploader(&streamVideoTestStore{}, "video/", 1024, client).Upload(context.Background(), "task", "https://cdn.invalid/file")
	require.ErrorContains(t, err, "exceeds")
	paths, err := filepath.Glob(filepath.Join(temp, "sub-ms-video-*.tmp"))
	require.NoError(t, err)
	require.Empty(t, paths)
}

func TestVideoRetryBoundsAndReviewView(t *testing.T) {
	require.Equal(t, 10*time.Second, VideoRetryDelay(1))
	require.Equal(t, 20*time.Second, VideoRetryDelay(2))
	require.Equal(t, 300*time.Second, VideoRetryDelay(99))
	url := "https://secret.invalid/video"
	v := videoTaskToView(&VideoTask{Status: VideoTaskFailed, UpstreamVideoURL: &url, WorkPhase: VideoWorkReview, ExpiresAt: time.Now().Add(-time.Hour)})
	require.Equal(t, "in_progress", v.Status)
	require.True(t, v.RequiresReview)
	require.Nil(t, v.Video)
}

func TestVideoCostCannotExceedHoldBeforeTransfer(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		hold                       float64
		simple, keyLimit, rejected bool
	}{
		{"insufficient", 0.7, false, false, true},
		{"equal", 0.8, false, false, false},
		{"free_simple", 0, true, false, false},
		{"simple_limit", 0.7, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, repo, _, _ := auditVideoFixture(t)
			task := repo.tasks["vidtask_audit"]
			task.HoldAmount = &tc.hold
			task.BillingSnapshot = &VideoBillingSnapshot{Pricing: s.pricing.(*auditVideoPricing).pricing, RateMultiplier: 1, SimpleMode: tc.simple, SimpleModeKeyRateLimit: tc.keyLimit}
			if tc.rejected {
				s.uploader = nil
			}
			out, err := s.Get(context.Background(), VideoTaskOwner{UserID: 1, APIKeyID: 1}, task.TaskID)
			if tc.rejected {
				require.ErrorContains(t, err, "reserved amount")
				require.Nil(t, out)
				require.Nil(t, task.UpstreamVideoURL)
			} else {
				require.NoError(t, err)
				require.NotNil(t, out.Settlement)
			}
		})
	}
}
