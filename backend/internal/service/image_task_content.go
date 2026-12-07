package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const ImageTaskContentMaxBytes int64 = 25_000_000

var imageTaskContentID = regexp.MustCompile(`^imgtask_[a-f0-9]{32}$`)
var imageTaskContentSlots = make(chan struct{}, 4)

func imageTaskResultURLs(result json.RawMessage) []string {
	var value struct {
		Data []struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	if json.Unmarshal(result, &value) != nil {
		return nil
	}
	urls := make([]string, len(value.Data))
	for index, item := range value.Data {
		urls[index] = item.URL
	}
	return urls
}

func validImageTaskContentURL(raw string) bool {
	if raw == "" || len(raw) > 8192 || strings.ContainsAny(raw, "\r\n") {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil && !isBlockedImageDownloadHost(u.Hostname())
}

func imageTaskContentPaths(task *ImageTaskRecord) []string {
	if task.Status != ImageTaskStatusCompleted || !imageTaskContentID.MatchString(task.ID) {
		return nil
	}
	paths := []string{}
	for index, raw := range imageTaskResultURLs(task.Result) {
		if index >= 16 {
			break
		}
		if validImageTaskContentURL(raw) {
			paths = append(paths, "/v1/images/tasks/"+task.ID+"/content/"+strconv.Itoa(index))
		}
	}
	return paths
}

// ReadImageContent retrieves an existing stored result after exact task ownership.
// It never schedules generation, writes task data, or forwards API credentials.
func (s *ImageTaskService) ReadImageContent(ctx context.Context, owner ImageTaskOwner, taskID string, index int) ([]byte, string, error) {
	if !imageTaskContentID.MatchString(taskID) || index < 0 || index >= 16 {
		return nil, "", ErrImageTaskNotFound
	}
	task, err := s.Get(ctx, owner, taskID)
	if err != nil {
		return nil, "", err
	}
	urls := imageTaskResultURLs(task.Result)
	if task.Status != ImageTaskStatusCompleted || index >= len(urls) || !validImageTaskContentURL(urls[index]) {
		return nil, "", ErrImageTaskNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	select {
	case imageTaskContentSlots <- struct{}{}:
		defer func() { <-imageTaskContentSlots }()
	case <-ctx.Done():
		return nil, "", ErrImageTaskUnavailable
	}
	// Reuse the existing byte-sniffing, bounded image downloader and its
	// per-hop public-address/DNS/socket protections. No arbitrary URL parameter.
	downloader := NewImageResultUploader(nil, "", ImageTaskContentMaxBytes, nil)
	if uploader, _ := s.current(); uploader != nil {
		downloader.httpClient = uploader.httpClient
	}
	data, media, err := downloader.download(ctx, urls[index])
	if err != nil {
		return nil, "", infraerrors.New(http.StatusBadGateway, "IMAGE_CONTENT_UNAVAILABLE", "Stored image could not be read; refresh the existing task or check storage access. No image was regenerated.")
	}
	switch media {
	case "image/png", "image/jpeg", "image/webp", "image/avif", "image/gif":
		return data, media, nil
	default:
		return nil, "", infraerrors.New(http.StatusBadGateway, "IMAGE_CONTENT_UNAVAILABLE", "Stored result is not a supported image")
	}
}
