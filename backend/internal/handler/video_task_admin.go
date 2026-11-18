package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *VideoTaskHandler) AdminTranslation(c *gin.Context) {
	role, ok := middleware.GetUserRoleFromContext(c)
	if !ok || role != service.RoleAdmin {
		response.Forbidden(c, "administrator authentication required")
		return
	}
	trace, err := h.tasks.AdminTranslation(c.Request.Context(), c.Param("task_id"))
	if err != nil {
		videoTaskError(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	response.Success(c, trace)
}

func (h *VideoTaskHandler) PreviewAdaptation(c *gin.Context) {
	role, ok := middleware.GetUserRoleFromContext(c)
	if !ok || role != service.RoleAdmin {
		response.Forbidden(c, "administrator authentication required")
		return
	}
	var body struct {
		SourceID string          `json:"source_id"`
		Request  json.RawMessage `json:"request"`
	}
	var req service.VideoRequest
	var err error
	if strings.HasPrefix(strings.ToLower(c.ContentType()), "multipart/form-data") {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, videoMultipartTotalImageBytes+(2<<20))
		body.SourceID = c.Query("source_id")
		req, body.Request, err = parseVideoTaskMultipart(c)
	} else {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
		if err = c.ShouldBindJSON(&body); err != nil {
			response.BadRequest(c, "Invalid video preview request")
			return
		}
		req, err = parseVideoTaskRequest(body.Request)
	}
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	preview, err := h.tasks.PreviewAdaptation(c.Request.Context(), body.SourceID, req, service.VideoNormalizationTrace(body.Request, req))
	if err != nil {
		videoTaskError(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	response.Success(c, preview)
}

func (h *VideoTaskHandler) AdminPreview(c *gin.Context) {
	role, ok := middleware.GetUserRoleFromContext(c)
	if !ok || role != "admin" {
		response.Forbidden(c, "administrator authentication required")
		return
	}
	preview, err := h.tasks.AdminPreview(c.Request.Context(), c.Param("task_id"))
	if err != nil {
		videoTaskError(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("Referrer-Policy", "no-referrer")
	response.Success(c, preview)
}

func (h *VideoTaskHandler) AdminList(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "30"))
	offset, _ := strconv.Atoi(c.Query("offset"))
	account, _ := strconv.ParseInt(c.Query("account_id"), 10, 64)
	rows, total, err := h.tasks.AdminList(c.Request.Context(), service.VideoTaskFilter{Phase: c.Query("phase"), Status: c.Query("status"), AccountID: account, Search: c.Query("q"), Limit: limit, Offset: offset})
	if err != nil {
		videoTaskError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, gin.H{"items": rows, "total": total})
}

func (h *VideoTaskHandler) AdminActions(c *gin.Context) {
	actions, err := h.tasks.AdminActions(c.Request.Context(), c.Param("task_id"))
	if err != nil {
		videoTaskError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, actions)
}

func (h *VideoTaskHandler) AdminAction(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "administrator authentication required")
		return
	}
	var body struct {
		Action         string `json:"action"`
		Reason         string `json:"reason"`
		ProviderTaskID string `json:"provider_task_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "invalid action")
		return
	}
	err := h.tasks.AdminAction(c.Request.Context(), service.VideoTaskAction{TaskID: c.Param("task_id"), ActorID: subject.UserID, Action: body.Action, Reason: body.Reason, ProviderTaskID: body.ProviderTaskID})
	if err != nil {
		videoTaskError(c, err)
		return
	}
	response.Success(c, gin.H{"accepted": true})
}
