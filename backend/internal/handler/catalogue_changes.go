package handler

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *ModelPlazaHandler) catalogueAccess(c *gin.Context) (service.CatalogueAccess, bool) {
	a := service.CatalogueAccess{}
	if h.changes == nil || h.settingService == nil {
		response.NotFound(c, "Model plaza is not enabled")
		return a, false
	}
	rt := h.settingService.GetModelPlazaRuntime(c.Request.Context())
	if !rt.Enabled {
		response.NotFound(c, "Model plaza is not enabled")
		return a, false
	}
	subject, authed := middleware.GetAuthSubjectFromContext(c)
	if rt.RequireAuth && !authed {
		response.Unauthorized(c, "Authentication required")
		return a, false
	}
	if authed {
		a.UserID = subject.UserID
		allowed, restricted, err := h.apiKeyService.GetUserGroupVisibility(c.Request.Context(), subject.UserID)
		if err != nil {
			response.ErrorFrom(c, err)
			return a, false
		}
		a.RestrictPublic = restricted
		for id := range allowed {
			a.AllowedGroups = append(a.AllowedGroups, id)
		}
		a.Denied, err = h.apiKeyService.GetUserGroupDeniedModels(c.Request.Context(), subject.UserID)
		if err != nil {
			response.ErrorFrom(c, err)
			return a, false
		}
	}
	c.Header("Cache-Control", "private, no-store")
	return a, true
}
func (h *ModelPlazaHandler) Changes(c *gin.Context) {
	a, ok := h.catalogueAccess(c)
	if !ok {
		return
	}
	kind := c.Query("kind")
	if kind != "" && kind != "added" && kind != "removed" && kind != "price" {
		response.BadRequest(c, "Invalid change type")
		return
	}
	before, err := strconv.ParseInt(c.DefaultQuery("before", "0"), 10, 64)
	if err != nil || before < 0 {
		response.BadRequest(c, "Invalid cursor")
		return
	}
	read, err := strconv.ParseInt(c.DefaultQuery("read_through", "0"), 10, 64)
	if err != nil || read < 0 {
		response.BadRequest(c, "Invalid read marker")
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "30"))
	if err != nil || limit < 1 || limit > 100 {
		response.BadRequest(c, "Invalid limit")
		return
	}
	feed, err := h.changes.Feed(c.Request.Context(), a, kind, before, limit, read)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, feed)
}
func (h *ModelPlazaHandler) ReadChanges(c *gin.Context) {
	a, ok := h.catalogueAccess(c)
	if !ok {
		return
	}
	if a.UserID <= 0 {
		response.Unauthorized(c, "Authentication required")
		return
	}
	var body struct {
		Through int64 `json:"through_id"`
	}
	if c.ShouldBindJSON(&body) != nil || body.Through < 0 {
		response.BadRequest(c, "Invalid read marker")
		return
	}
	if err := h.changes.MarkRead(c.Request.Context(), a, body.Through); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"ok": true})
}

// Capture around successful configuration writes; failed writes never fabricate
// an event. Feed refresh also reconciles changes made by imports/other instances.
func (h *ModelPlazaHandler) WatchCatalogue(c *gin.Context) {
	path := strings.TrimPrefix(c.Request.URL.Path, "/api/v1/admin/")
	relevant := path == "channels" || strings.HasPrefix(path, "channels/") || path == "groups" || strings.HasPrefix(path, "groups/")
	write := c.Request.Method == "POST" || c.Request.Method == "PUT" || c.Request.Method == "PATCH" || c.Request.Method == "DELETE"
	if h.changes == nil || !write || !relevant {
		c.Next()
		return
	}
	capture := func(ctx context.Context) {
		if err := h.changes.Capture(ctx); err != nil {
			slog.Warn("catalogue_change_capture_failed", "error", err)
		}
	}
	capture(c.Request.Context())
	c.Next()
	if c.Writer.Status() < 400 {
		capture(context.WithoutCancel(c.Request.Context()))
	}
}
