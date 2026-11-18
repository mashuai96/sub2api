package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const videoContentLinkTTL = 15 * time.Minute

var (
	ErrVideoContentRange = infraerrors.New(http.StatusRequestedRangeNotSatisfiable, "VIDEO_RANGE_INVALID", "request one valid video byte range")
	videoByteRange       = regexp.MustCompile(`^bytes=([0-9]+-[0-9]*|-[0-9]+)$`)
	videoContentTaskID   = regexp.MustCompile(`^vidtask_[a-zA-Z0-9_-]+$`)
)

type VideoContent struct {
	Body         io.ReadCloser
	ContentType  string
	Length       int64
	ContentRange string
}

// Only the configured object store can implement this port; request URLs are never fetched.
type VideoContentStorage interface {
	OpenVideo(context.Context, string, string) (*VideoContent, error)
}

func (s *VideoTaskService) contentDeliveryEnabled() bool {
	if s == nil || s.cfg == nil || len(s.cfg.JWT.Secret) < 32 || s.uploader == nil {
		return false
	}
	storage, ok := s.uploader.currentStorage()
	if !ok {
		return false
	}
	_, ok = storage.(VideoContentStorage)
	return ok
}

func (s *VideoTaskService) contentSignature(task *VideoTask, expiry int64) string {
	mac := hmac.New(sha256.New, []byte(s.cfg.JWT.Secret))
	fmt.Fprintf(mac, "video-content-v1\n%s\n%s\n%d", task.TaskID, *task.StorageKey, expiry)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func videoContentReady(task *VideoTask) bool {
	return task != nil && task.Status == VideoTaskSucceeded && task.StorageDeletedAt == nil &&
		task.StorageKey != nil && *task.StorageKey != "" && task.ExpiresAt.After(time.Now()) &&
		task.PendingSettlement == nil && videoContentTaskID.MatchString(task.TaskID)
}

func (s *VideoTaskService) contentLink(task *VideoTask) (string, error) {
	if !videoContentReady(task) {
		return "", ErrVideoTaskNotFound
	}
	expiry := time.Now().Add(videoContentLinkTTL)
	if task.ExpiresAt.Before(expiry) {
		expiry = task.ExpiresAt
	}
	query := url.Values{"expires": {strconv.FormatInt(expiry.Unix(), 10)}, "signature": {s.contentSignature(task, expiry.Unix())}}
	return "/api/video-content/" + task.TaskID + "?" + query.Encode(), nil
}

func (s *VideoTaskService) contentLinkByKey(ctx context.Context, key string) (string, error) {
	id := strings.TrimSuffix(path.Base(key), path.Ext(key))
	if !videoContentTaskID.MatchString(id) {
		return "", ErrVideoTaskNotFound
	}
	task, err := s.repo.GetByTaskID(ctx, id)
	if err != nil {
		return "", err
	}
	if task == nil || task.StorageKey == nil || *task.StorageKey != key {
		return "", ErrVideoTaskNotFound
	}
	return s.contentLink(task)
}

func (s *VideoTaskService) OpenSignedContent(ctx context.Context, id, expiryText, signature, byteRange string) (*VideoContent, error) {
	if !s.contentDeliveryEnabled() || !videoContentTaskID.MatchString(id) || len(signature) > 64 {
		return nil, ErrVideoTaskNotFound
	}
	expiry, err := strconv.ParseInt(expiryText, 10, 64)
	if err != nil || expiry <= time.Now().Unix() || expiry > time.Now().Add(videoContentLinkTTL+time.Minute).Unix() {
		return nil, ErrVideoTaskNotFound
	}
	task, err := s.repo.GetByTaskID(ctx, id)
	if err != nil || !videoContentReady(task) {
		return nil, ErrVideoTaskNotFound
	}
	if !hmac.Equal([]byte(signature), []byte(s.contentSignature(task, expiry))) {
		return nil, ErrVideoTaskNotFound
	}
	if byteRange != "" && (len(byteRange) > 100 || !videoByteRange.MatchString(byteRange)) {
		return nil, ErrVideoContentRange
	}
	storage, ok := s.uploader.currentStorage()
	if !ok {
		return nil, ErrVideoStorageUnavailable
	}
	reader, ok := storage.(VideoContentStorage)
	if !ok {
		return nil, ErrVideoStorageUnavailable
	}
	content, err := reader.OpenVideo(ctx, *task.StorageKey, byteRange)
	if err != nil {
		return nil, err
	}
	if content == nil || content.Body == nil || content.Length < 0 || content.Length > s.uploader.maxDownloadBytes {
		if content != nil && content.Body != nil {
			_ = content.Body.Close()
		}
		return nil, ErrVideoStorageUnavailable
	}
	return content, nil
}
