package handler

import (
	"net/http"
	"strconv"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *AsyncImageHandler) Content(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Referrer-Policy", "no-referrer")
	if !h.pollable() {
		imageTaskError(c, service.ErrImageTaskUnavailable)
		return
	}
	key, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || key == nil || key.UserID <= 0 || key.ID <= 0 {
		imageTaskError(c, service.ErrImageTaskForbidden)
		return
	}
	index, err := strconv.Atoi(c.Param("index"))
	if err != nil || strconv.Itoa(index) != c.Param("index") {
		imageTaskError(c, service.ErrImageTaskNotFound)
		return
	}
	data, media, err := h.tasks.ReadImageContent(c.Request.Context(), service.ImageTaskOwner{UserID: key.UserID, APIKeyID: key.ID}, c.Param("task_id"), index)
	if err != nil {
		imageTaskError(c, err)
		return
	}
	c.Data(http.StatusOK, media, data)
}
