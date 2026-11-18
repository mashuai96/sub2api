package handler

import (
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *VideoTaskHandler) SignedContent(c *gin.Context) {
	if !h.available() {
		videoTaskError(c, service.ErrVideoStorageUnavailable)
		return
	}
	content, err := h.tasks.OpenSignedContent(c.Request.Context(), c.Param("task_id"), c.Query("expires"), c.Query("signature"), c.GetHeader("Range"))
	if err != nil {
		videoTaskError(c, err)
		return
	}
	defer content.Body.Close()
	c.Header("Cache-Control", "private, no-store")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Accept-Ranges", "bytes")
	c.Header("Content-Type", content.ContentType)
	c.Header("Content-Length", strconv.FormatInt(content.Length, 10))
	status := http.StatusOK
	if content.ContentRange != "" {
		c.Header("Content-Range", content.ContentRange)
		status = http.StatusPartialContent
	}
	c.Status(status)
	if c.Request.Method != http.MethodHead {
		_, _ = io.CopyN(c.Writer, content.Body, content.Length)
	}
}

// API clients need an absolute URL; the same-origin UI can use the relative capability URL.
func videoPublicView(c *gin.Context, view *service.VideoTaskView) *service.VideoTaskView {
	if view == nil || view.Video == nil || !strings.HasPrefix(view.Video.URL, "/api/video-content/") {
		return view
	}
	host, err := url.Parse("http://" + c.Request.Host)
	if err != nil || host.Host != c.Request.Host || host.User != nil || host.Path != "" {
		return view
	}
	scheme := "http"
	if c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	view.Video.URL = scheme + "://" + host.Host + view.Video.URL
	return view
}
