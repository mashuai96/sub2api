package handler

import (
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/internal/upstreamcontract"
	"github.com/gin-gonic/gin"
)

// Scope is the authenticated entrance group, before composite routing/failover.
// Reading a single immutable snapshot keeps a stream stable while admins edit.
func UpstreamContractMiddleware(settings *service.SettingService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if settings == nil || settings.UpstreamContract == nil || c.Request == nil || strings.EqualFold(c.GetHeader("Upgrade"), "websocket") {
			c.Next()
			return
		}
		path := c.Request.URL.Path
		protocol := ""
		switch {
		case strings.HasSuffix(path, "/messages/count_tokens"):
			protocol = "count_tokens"
		case strings.HasSuffix(path, "/messages"):
			protocol = "messages"
		case strings.HasSuffix(path, "/chat/completions"):
			protocol = "chat_completions"
		case strings.HasSuffix(path, "/responses"):
			protocol = "responses"
		default:
			c.Next()
			return
		}
		group, _ := c.Request.Context().Value(ctxkey.Group).(*service.Group)
		if group == nil {
			c.Next()
			return
		}
		manager := settings.UpstreamContract
		policy := manager.Runtime(c.Request.Context())
		c.Request = c.Request.WithContext(upstreamcontract.WithScope(c.Request.Context(), policy, group.ID))
		if !policy.Applies(group.ID) || !policy.Monitor {
			c.Next()
			return
		}
		original := c.Writer
		writer := &contractCaptureWriter{ResponseWriter: original}
		c.Writer = writer
		defer func() { c.Writer = original }()
		c.Next()
		if writer.observer == nil {
			return
		}
		events := writer.observer.Finish(original.Header())
		manager.NoteSkipped(writer.observer.Skipped())
		ctx := c.Request.Context()
		requestID, _ := ctx.Value(ctxkey.ClientRequestID).(string)
		accountID, _ := ctx.Value(ctxkey.AccountID).(int64)
		model, _ := ctx.Value(ctxkey.Model).(string)
		for kind, reason := range events {
			manager.Record(upstreamcontract.Event{RequestID: requestID, GroupID: group.ID, AccountID: accountID, Model: model, Protocol: protocol, Kind: kind, Reason: reason, HTTPStatus: original.Status(), Streaming: writer.observer.Streaming})
		}
	}
}

type contractCaptureWriter struct {
	gin.ResponseWriter
	observer *upstreamcontract.Observer
}

func (w *contractCaptureWriter) observe(p []byte) {
	if w.observer == nil {
		w.observer = upstreamcontract.NewObserver(strings.Contains(w.Header().Get("Content-Type"), "text/event-stream"))
		w.observer.HTTPStatus = w.Status()
	}
	w.observer.Feed(p)
}
func (w *contractCaptureWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	if n > 0 && n <= len(p) {
		w.observe(p[:n])
	}
	return n, err
}
func (w *contractCaptureWriter) WriteString(s string) (int, error) {
	n, err := w.ResponseWriter.WriteString(s)
	if n > 0 && n <= len(s) {
		w.observe([]byte(s[:n]))
	}
	return n, err
}
func (w *contractCaptureWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *contractCaptureWriter) FlushError() error {
	return http.NewResponseController(w.ResponseWriter).Flush()
}
