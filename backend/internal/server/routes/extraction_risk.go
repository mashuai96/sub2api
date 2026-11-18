package routes

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/extractionrisk"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func registerExtractionRiskRoutes(admin *gin.RouterGroup, settings *service.SettingService) {
	if settings == nil || settings.ExtractionRisk == nil {
		return
	}
	m := settings.ExtractionRisk
	fail := func(c *gin.Context, err error) {
		var denial *extractionrisk.Denial
		if errors.As(err, &denial) {
			response.Error(c, denial.Status, denial.Message)
		} else {
			response.Error(c, http.StatusServiceUnavailable, "风险控制存储暂时不可用")
		}
	}
	admin.GET("/extraction-risk", func(c *gin.Context) {
		p, err := m.Policy(c.Request.Context())
		if err != nil {
			fail(c, err)
			return
		}
		users, err := m.Users(c.Request.Context())
		if err != nil {
			fail(c, err)
			return
		}
		keys, err := m.Keys(c.Request.Context())
		if err != nil {
			fail(c, err)
			return
		}
		accounts, err := m.PinAccounts(c.Request.Context())
		if err != nil {
			fail(c, err)
			return
		}
		before, _ := strconv.ParseInt(c.Query("before"), 10, 64)
		events, err := m.Events(c.Request.Context(), before)
		if err != nil {
			fail(c, err)
			return
		}
		response.Success(c, gin.H{"policy": p, "users": users, "keys": keys, "pin_accounts": accounts, "events": events, "health": m.Health(c.Request.Context()), "coverage": []string{"openai_responses", "openai_chat_completions", "openai_messages", "responses_websocket_turns"}, "recovery": "manual_review; key_pins_expire", "timezone": "Asia/Shanghai"})
	})
	admin.PUT("/extraction-risk", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
		var p extractionrisk.Policy
		if err := c.ShouldBindJSON(&p); err != nil {
			response.BadRequest(c, "配置格式无效")
			return
		}
		if err := p.Validate(); err != nil {
			response.BadRequest(c, err.Error())
			return
		}
		if err := settings.ValidateExtractionIsolation(c.Request.Context(), p); err != nil {
			response.BadRequest(c, err.Error())
			return
		}
		subject, ok := middleware.GetAuthSubjectFromContext(c)
		if !ok {
			response.Error(c, 403, "Administrator identity required")
			return
		}
		saved, err := m.Save(c.Request.Context(), p, subject.UserID)
		if err != nil {
			fail(c, err)
			return
		}
		response.Success(c, saved)
	})
	admin.POST("/extraction-risk/users/:id/release", func(c *gin.Context) {
		var input struct {
			Generation int64  `json:"generation"`
			Reason     string `json:"reason"`
		}
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 || c.ShouldBindJSON(&input) != nil {
			response.BadRequest(c, "用户或解除原因无效")
			return
		}
		subject, ok := middleware.GetAuthSubjectFromContext(c)
		if !ok {
			response.Error(c, 403, "Administrator identity required")
			return
		}
		if err = m.Release(c.Request.Context(), id, subject.UserID, input.Generation, input.Reason); err != nil {
			fail(c, err)
			return
		}
		response.Success(c, gin.H{"released": true})
	})
	admin.PUT("/extraction-risk/keys/:id", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
		var input struct {
			Generation int64  `json:"generation"`
			Minutes    int    `json:"minutes"`
			Release    bool   `json:"release"`
			Reason     string `json:"reason"`
		}
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 || c.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Reason) == "" || len(input.Reason) > 200 || (!input.Release && (input.Minutes < 1 || input.Minutes > 43200)) {
			response.BadRequest(c, "Key、期限或操作原因无效")
			return
		}
		subject, ok := middleware.GetAuthSubjectFromContext(c)
		if !ok {
			response.Error(c, 403, "Administrator identity required")
			return
		}
		if err = m.UpdatePin(c.Request.Context(), id, subject.UserID, input.Generation, input.Minutes, input.Release, input.Reason); err != nil {
			fail(c, err)
			return
		}
		response.Success(c, gin.H{"updated": true})
	})
}
