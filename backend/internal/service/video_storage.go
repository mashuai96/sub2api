package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	// defaultVideoMaxDownloadBytes 是单个视频的下载上限。默认 200 MiB：
	// 1080p/15s 大约 20–40 MiB，留足余量；超过上限说明配置或上游异常。
	defaultVideoMaxDownloadBytes int64 = 200 << 20
	// videoDownloadTimeout 给大文件留足下载时间，比图片的 60s 长得多。
	videoDownloadTimeout = 5 * time.Minute
)

// defaultVideoDownloadHTTPClient 是进程内共享的视频下载客户端。
// 复用图片下载的 SSRF 防护（拒绝回环/私网/链路本地/云元数据地址），
// 只把超时放宽到适合大文件。
var defaultVideoDownloadHTTPClient = sync.OnceValue(func() *http.Client {
	client := *newImageDownloadHTTPClient(http.ProxyFromEnvironment)
	client.Timeout = videoDownloadTimeout
	return &client
})

// VideoResultUploader 把上游视频下载下来转存到对象存储。
//
// 这是"不透传上游地址"这条需求的落地点：任务完成时必须经过它，
// 成功后才把 VideoResult.URL 换成自有地址；失败时保留上游地址供期限内
// 重试，最终过期仍未转存才释放预留金额，**不得回退返回上游 URL**。
type VideoResultUploader struct {
	// storage 是固定绑定（测试或直接注入）；resolve 用于跟随后台设置热切换。
	storage          ImageStorage
	resolve          func() (ImageStorage, bool)
	httpClient       *http.Client
	prefix           string
	maxDownloadBytes int64
	downloadSlots    chan struct{}
}

// NewVideoResultUploaderWithResolver 构造一个存储来源由 resolver 决定的上传器。
// 后台改对象存储配置后无需重启即可生效，与异步生图的处理方式一致。
func NewVideoResultUploaderWithResolver(
	resolve func() (ImageStorage, bool),
	prefix string,
	maxDownloadBytes int64,
	httpClient *http.Client,
) *VideoResultUploader {
	u := NewVideoResultUploader(nil, prefix, maxDownloadBytes, httpClient)
	u.resolve = resolve
	return u
}

// currentStorage 返回当前生效的对象存储实现。
func (u *VideoResultUploader) currentStorage() (ImageStorage, bool) {
	if u == nil {
		return nil, false
	}
	if u.resolve != nil {
		storage, ok := u.resolve()
		if !ok || storage == nil {
			return nil, false
		}
		return storage, true
	}
	if u.storage == nil {
		return nil, false
	}
	return u.storage, true
}

func NewVideoResultUploader(storage ImageStorage, prefix string, maxDownloadBytes int64, httpClient *http.Client) *VideoResultUploader {
	if httpClient == nil {
		httpClient = defaultVideoDownloadHTTPClient()
	}
	if maxDownloadBytes <= 0 {
		maxDownloadBytes = defaultVideoMaxDownloadBytes
	}
	if prefix == "" {
		prefix = "video/"
	}
	return &VideoResultUploader{
		storage:          storage,
		httpClient:       httpClient,
		prefix:           prefix,
		maxDownloadBytes: maxDownloadBytes,
		downloadSlots:    make(chan struct{}, 2),
	}
}

// Enabled 报告对象存储是否可用。不可用时提交阶段就应拒绝，
// 而不是等视频生成完才发现存不了（那时上游的钱已经花了）。
func (u *VideoResultUploader) Enabled() bool {
	_, ok := u.currentStorage()
	return ok
}

// VideoObjectDeleter 是对象存储的可选删除能力。
//
// 独立成可选接口而不是塞进 ImageStorage：图片链路不需要删除语义，
// 强加会迫使所有实现跟着改。视频清理通过类型断言使用，不支持删除的
// 实现只会跳过清理（保留对象，交给 bucket lifecycle 规则兜底）。
type VideoObjectDeleter interface {
	Delete(ctx context.Context, key string) error
}

// VideoStreamStorage keeps large videos off the Go heap without changing image callers.
type VideoStreamStorage interface {
	SaveReader(context.Context, string, string, io.ReadSeeker, int64) (string, error)
}

func (u *VideoResultUploader) DownloadURL(ctx context.Context, key string) (string, error) {
	storage, ok := u.currentStorage()
	if !ok {
		return "", ErrVideoStorageUnavailable
	}
	if signer, ok := storage.(interface {
		DownloadURL(context.Context, string) (string, error)
	}); ok {
		return signer.DownloadURL(ctx, key)
	}
	return "", nil
}

// StoredVideo 是转存结果。
type StoredVideo struct {
	URL         string
	ContentType string
	SizeBytes   int64
	Key         string
	// At 是转存完成时间，落库到 video_tasks.stored_at。
	At time.Time
}

// Upload 下载上游视频并转存，返回自有 URL。无需额外请求头时用这个入口。
func (u *VideoResultUploader) Upload(ctx context.Context, taskID, upstreamURL string) (*StoredVideo, error) {
	return u.UploadWithHeaders(ctx, taskID, upstreamURL, nil)
}

// UploadWithHeaders 在下载上游产物时附带请求头。
//
// OpenAI Videos 协议的 /v1/videos/{id}/content 端点要求 Bearer 鉴权，
// 不带凭证只会拿到 401。headers 为 nil 时行为与 Upload 完全一致。
func (u *VideoResultUploader) UploadWithHeaders(ctx context.Context, taskID, upstreamURL string, headers map[string]string) (*StoredVideo, error) {
	// Both background jobs and client polls share this bound; distinct tasks
	// cannot allocate an unbounded number of 200 MiB download buffers.
	if u.downloadSlots != nil {
		select {
		case u.downloadSlots <- struct{}{}:
			defer func() { <-u.downloadSlots }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if !u.Enabled() {
		return nil, errors.New("object storage is not configured")
	}
	upstreamURL = strings.TrimSpace(upstreamURL)
	if upstreamURL == "" {
		return nil, errors.New("upstream returned no video url")
	}

	storage, ok := u.currentStorage()
	if !ok {
		return nil, errors.New("object storage is not configured")
	}

	file, contentType, size, err := u.download(ctx, upstreamURL, headers)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close(); _ = os.Remove(file.Name()) }()

	key := u.buildKey(taskID, contentType)
	var stored string
	if stream, ok := storage.(VideoStreamStorage); ok {
		stored, err = stream.SaveReader(ctx, key, contentType, file, size)
	} else {
		// Compatibility for small test/custom stores; never allocate a 200 MiB buffer.
		if size > 8<<20 {
			return nil, errors.New("video storage must support streaming uploads for files above 8 MiB")
		}
		var data []byte
		data, err = io.ReadAll(file)
		if err == nil {
			stored, err = storage.Save(ctx, key, contentType, data)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("upload video to object storage: %w", err)
	}
	return &StoredVideo{
		URL:         stored,
		ContentType: contentType,
		SizeBytes:   size,
		Key:         key,
		At:          time.Now().UTC(),
	}, nil
}

// download 拉取上游视频字节，带大小上限与 SSRF 防护。
// headers 用于需要鉴权的上游产物端点（如 OpenAI Videos 的 /content）。
func (u *VideoResultUploader) download(ctx context.Context, upstreamURL string, headers map[string]string) (file *os.File, contentType string, size int64, err error) {
	reqCtx, cancel := context.WithTimeout(ctx, videoDownloadTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, upstreamURL, nil)
	if err != nil {
		return nil, "", 0, fmt.Errorf("build video download request: %w", err)
	}
	req.Header.Set("Accept", "video/*,*/*")
	for key, value := range headers {
		if strings.TrimSpace(key) == "" || value == "" {
			continue
		}
		req.Header.Set(key, value)
	}

	client := *u.httpClient
	previousRedirect := client.CheckRedirect
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many video download redirects")
		}
		// Go forwards sensitive headers to subdomains by default. Video URLs are
		// untrusted: credentials must never leave the exact original origin.
		if !strings.EqualFold(next.URL.Host, req.URL.Host) || next.URL.Scheme != req.URL.Scheme {
			for key := range headers {
				next.Header.Del(key)
			}
			next.Header.Del("Authorization")
			next.Header.Del("Cookie")
		}
		if previousRedirect != nil {
			return previousRedirect(next, via)
		}
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", 0, fmt.Errorf("download upstream video: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", 0, fmt.Errorf("download upstream video: status %d", resp.StatusCode)
	}
	if resp.ContentLength > u.maxDownloadBytes {
		return nil, "", 0, fmt.Errorf("video exceeds max download size of %d bytes", u.maxDownloadBytes)
	}

	file, err = os.CreateTemp("", "sub-ms-video-*.tmp")
	if err != nil {
		return nil, "", 0, err
	}
	temp := file
	// Linux keeps the open descriptor valid; unlink now so a crash cannot leave
	// hundreds of MiB of orphaned temporary video files behind.
	_ = os.Remove(temp.Name())
	defer func() {
		if err != nil {
			_ = temp.Close()
			_ = os.Remove(temp.Name())
		}
	}()
	size, err = io.CopyBuffer(file, io.LimitReader(resp.Body, u.maxDownloadBytes+1), make([]byte, 32<<10))
	if err != nil {
		return nil, "", 0, fmt.Errorf("read upstream video: %w", err)
	}
	if size > u.maxDownloadBytes {
		return nil, "", 0, fmt.Errorf("video exceeds max download size of %d bytes", u.maxDownloadBytes)
	}
	if size == 0 {
		return nil, "", 0, errors.New("upstream returned an empty video body")
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return nil, "", 0, err
	}
	header := make([]byte, 512)
	n, readErr := file.Read(header)
	if readErr != nil && readErr != io.EOF {
		return nil, "", 0, readErr
	}
	contentType = detectVideoContentType(header[:n], resp.Header.Get("Content-Type"))
	if contentType == "" {
		return nil, "", 0, errors.New("upstream response is not a supported video")
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return nil, "", 0, err
	}
	return file, contentType, size, nil
}

// Delete 删除已转存的对象。底层不支持删除时返回 false。
func (u *VideoResultUploader) Delete(ctx context.Context, key string) (bool, error) {
	storage, ok := u.currentStorage()
	if !ok {
		return false, nil
	}
	deleter, ok := storage.(VideoObjectDeleter)
	if !ok {
		return false, nil
	}
	return true, deleter.Delete(ctx, key)
}

func (u *VideoResultUploader) buildKey(taskID, contentType string) string {
	safeID := strings.TrimSpace(taskID)
	if safeID == "" {
		safeID = "unknown"
	}
	// 任务 ID 只含 [a-z0-9_]，这里仍做一次清洗，避免未来改动引入路径穿越。
	safeID = sanitizeStorageKeySegment(safeID)
	return u.prefix + safeID + extensionForVideoContentType(contentType)
}

// sanitizeStorageKeySegment 只保留安全字符。
func sanitizeStorageKeySegment(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return b.String()
}

// detectVideoContentType 优先信任内容嗅探，其次上游声明的 Content-Type。
// 与图片版本的差别：接受 video/ 前缀，且兜底 mp4 而不是 png。
func detectVideoContentType(data []byte, declared string) string {
	sniffed := strings.TrimSpace(strings.Split(http.DetectContentType(data), ";")[0])
	if strings.HasPrefix(sniffed, "video/") {
		return sniffed
	}
	// Do not trust Content-Type: a CDN may return a JSON/HTML error with 200.
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		return "video/mp4"
	}
	// EBML containers are not identified by net/http's sniffer. Require their
	// signature as well as a known video MIME, not the MIME header alone.
	if len(data) >= 4 && string(data[:4]) == "\x1a\x45\xdf\xa3" {
		switch strings.ToLower(strings.TrimSpace(strings.Split(declared, ";")[0])) {
		case "video/webm":
			return "video/webm"
		case "video/x-matroska":
			return "video/x-matroska"
		}
	}
	return ""
}

// extensionForVideoContentType 返回视频文件扩展名。
// 注意不要复用图片版本的 default(".png")。
func extensionForVideoContentType(contentType string) string {
	switch {
	case strings.Contains(contentType, "mp4"):
		return ".mp4"
	case strings.Contains(contentType, "webm"):
		return ".webm"
	case strings.Contains(contentType, "quicktime"), strings.Contains(contentType, "mov"):
		return ".mov"
	case strings.Contains(contentType, "matroska"):
		return ".mkv"
	default:
		return ".mp4"
	}
}
