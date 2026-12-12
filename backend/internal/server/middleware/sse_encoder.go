package middleware

import (
	"compress/gzip"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"
)

// Only explicitly accepted gzip is eligible; a wildcard, ambiguous q values
// and empty/identity-only headers never enable encoding. Keep one encoder for
// the whole SSE response; every application Flush also sync-flushes DEFLATE.
func acceptsSSEGzip(h http.Header) bool {
	found := false
	gzipQ, identityQ := 0.0, -1.0
	for _, v := range h.Values("Accept-Encoding") {
		for _, entry := range strings.Split(v, ",") {
			fields := strings.Split(entry, ";")
			kind := strings.ToLower(strings.TrimSpace(fields[0]))
			if kind != "gzip" && kind != "identity" {
				continue
			}
			q := 1.0
			if len(fields) > 2 {
				return false
			}
			if len(fields) == 2 {
				name, value, ok := strings.Cut(strings.TrimSpace(fields[1]), "=")
				if !ok || !strings.EqualFold(strings.TrimSpace(name), "q") {
					return false
				}
				value = strings.TrimSpace(value)
				if len(value) > 5 || len(value) == 0 || strings.Trim(value, ".0123456789") != "" {
					return false
				}
				var err error
				q, err = strconv.ParseFloat(value, 64)
				if err != nil || q > 1 || q < 0 {
					return false
				}
			}
			if kind == "gzip" {
				if found {
					return false
				}
				found = true
				gzipQ = q
			} else {
				if identityQ >= 0 {
					return false
				}
				identityQ = q
			}
		}
	}
	return found && gzipQ > 0 && gzipQ >= identityQ
}
func noTransform(h http.Header) bool {
	for _, v := range h.Values("Cache-Control") {
		for _, s := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(s), "no-transform") {
				return true
			}
		}
	}
	return false
}

type sseEncoder struct {
	gin.ResponseWriter
	ctx     *gin.Context
	decided bool
	gz      *gzip.Writer
	bytes   int64
	failed  error
	closed  bool
}
type compressedSink struct{ w *sseEncoder }

func (s compressedSink) Write(p []byte) (int, error) {
	n, err := s.w.ResponseWriter.Write(p)
	s.w.bytes += int64(n)
	if n != len(p) && err == nil {
		err = io.ErrShortWrite
	}
	return n, err
}
func (w *sseEncoder) choose() {
	if w.decided {
		return
	}
	w.decided = true
	h := w.Header()
	typ, _, _ := mime.ParseMediaType(h.Get("Content-Type"))
	if w.Written() || w.Status() != 200 || typ != "text/event-stream" || h.Get("Content-Encoding") != "" || h.Get("Content-Range") != "" || noTransform(h) {
		return
	}
	k, ok := GetAPIKeyFromContext(w.ctx)
	if !ok || k == nil || k.Group == nil || k.Group.Platform != service.PlatformOpenAI || k.GroupID == nil {
		return
	}
	// Bound the first rollout to the affected group. An explicit allowlist can
	// replace it without touching accounts, customer keys, prices or routes.
	groups := os.Getenv("SUBMS_SSE_GZIP_GROUPS")
	allow := false
	for _, g := range strings.Split(groups, ",") {
		if strings.TrimSpace(g) == strconv.FormatInt(*k.GroupID, 10) {
			allow = true
			break
		}
	}
	if !allow {
		return
	}
	h.Add("Vary", "Accept-Encoding")
	if noTransform(w.ctx.Request.Header) || !acceptsSSEGzip(w.ctx.Request.Header) || w.ctx.Request.Header.Get("Range") != "" {
		return
	}
	h.Del("Content-Length")
	h.Del("Content-MD5")
	h.Del("ETag")
	h.Set("Content-Encoding", "gzip")
	h.Set("X-Accel-Buffering", "no")
	w.gz, _ = gzip.NewWriterLevel(compressedSink{w}, gzip.BestSpeed)
}
func (w *sseEncoder) WriteHeaderNow() { w.choose(); w.ResponseWriter.WriteHeaderNow() }
func (w *sseEncoder) Write(p []byte) (int, error) {
	w.choose()
	if w.gz == nil {
		return w.ResponseWriter.Write(p)
	}
	if w.failed != nil {
		return 0, w.failed
	}
	if w.closed {
		return 0, io.ErrClosedPipe
	}
	n, err := w.gz.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	if err != nil {
		w.failed = err
	}
	return n, err
}
func (w *sseEncoder) WriteString(s string) (int, error) { return w.Write([]byte(s)) }
func (w *sseEncoder) Flush()                            { _ = w.FlushError() }
func (w *sseEncoder) FlushError() error {
	w.choose()
	if w.failed != nil {
		return w.failed
	}
	if w.gz != nil && !w.closed {
		if err := w.gz.Flush(); err != nil {
			w.failed = err
			return err
		}
	}
	w.failed = service.FlushGatewayResponse(w.ResponseWriter)
	return w.failed
}
func (w *sseEncoder) finish() error {
	if w.gz == nil || w.closed {
		return w.failed
	}
	w.closed = true
	if w.failed != nil {
		return w.failed
	}
	w.failed = w.gz.Close()
	if w.failed == nil {
		w.failed = service.FlushGatewayResponse(w.ResponseWriter)
	}
	return w.failed
}
func (w *sseEncoder) Unwrap() http.ResponseWriter { return w.ResponseWriter }
