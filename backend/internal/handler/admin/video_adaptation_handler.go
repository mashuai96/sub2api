package admin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type VideoAdaptationHandler struct {
	settings *service.SettingService
	accounts func(context.Context) ([]service.VideoAdaptationAccount, error)
}

func NewVideoAdaptationHandler(settings *service.SettingService, accounts func(context.Context) ([]service.VideoAdaptationAccount, error)) *VideoAdaptationHandler {
	return &VideoAdaptationHandler{settings: settings, accounts: accounts}
}

func (h *AccountHandler) ListVideoAdaptationAccounts(ctx context.Context) ([]service.VideoAdaptationAccount, error) {
	out := []service.VideoAdaptationAccount{}
	for page := 1; page <= 100; page++ {
		accounts, total, err := h.adminService.ListAccounts(ctx, page, 200, "", "", "", "", 0, "", "id", "asc")
		if err != nil {
			return nil, err
		}
		for i := range accounts {
			if accounts[i].VideoProtocol() == "" {
				continue
			}
			a, err := service.VideoAdaptationAccountFromAccount(&accounts[i])
			if err != nil {
				return nil, errors.New("an existing video account has invalid adaptation settings")
			}
			out = append(out, a)
		}
		if int64(page*200) >= total {
			return out, nil
		}
	}
	return nil, errors.New("too many accounts to safely verify adaptation bindings")
}

func (h *VideoAdaptationHandler) Get(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	catalog, err := h.settings.GetVideoAdaptations(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	accounts := []service.VideoAdaptationAccount{}
	if c.Query("include_accounts") == "true" {
		accounts, err = h.accounts(c.Request.Context())
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
	}
	response.Success(c, struct {
		service.VideoAdaptationCatalog
		Accounts []service.VideoAdaptationAccount `json:"accounts"`
	}{catalog, accounts})
}

func (h *VideoAdaptationHandler) Save(c *gin.Context) {
	var body service.VideoAdaptationCatalog
	reader := http.MaxBytesReader(c.Writer, c.Request.Body, 2*1024*1024)
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		response.BadRequest(c, "Invalid video adaptation configuration")
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		response.BadRequest(c, "Unexpected trailing configuration")
		return
	}
	accounts, err := h.accounts(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	result, err := h.settings.SaveVideoAdaptations(c.Request.Context(), body, accounts)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *VideoAdaptationHandler) Portal(c *gin.Context) {
	v, err := h.settings.GetVideoPortal(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	response.Success(c, v)
}

func (h *VideoAdaptationHandler) Templates(c *gin.Context) {
	response.Success(c, service.VideoAdaptationTemplates())
}

func (h *VideoAdaptationHandler) SavePortal(c *gin.Context) {
	var v service.VideoPortalSettings
	if err := c.ShouldBindJSON(&v); err != nil {
		response.BadRequest(c, "Invalid video portal settings")
		return
	}
	if err := h.settings.SaveVideoPortal(c.Request.Context(), v); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, v)
}
