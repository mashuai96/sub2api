package admin

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type channelManagerService interface {
	ChannelControlRepository() (service.ChannelControlRepository, error)
	CreateChannelControlAccount(context.Context, service.ChannelControlCreate, map[string]any, map[string]any, int64) (int64, error)
}

func (h *AccountHandler) channelManager(c *gin.Context, write bool) (channelManagerService, service.ChannelControlRepository, bool) {
	if _, observer := service.ObserverGroupIDs(c.Request.Context()); observer || adminaccess.FromContext(c.Request.Context()) != nil {
		response.Forbidden(c, "Channel management requires an unrestricted administrator")
		return nil, nil, false
	}
	if write && os.Getenv("CHANNEL_MANAGER_CONTROL_ENABLED") != "true" {
		response.ErrorWithDetails(c, http.StatusConflict, "Main-site channel management is disabled", "CHANNEL_CONTROL_DISABLED", nil)
		return nil, nil, false
	}
	svc, ok := h.adminService.(channelManagerService)
	if !ok {
		response.Error(c, 503, "Channel management is unavailable")
		return nil, nil, false
	}
	repo, err := svc.ChannelControlRepository()
	if err != nil {
		channelManagerError(c, err)
		return nil, nil, false
	}
	return svc, repo, true
}

func channelManagerError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		response.Error(c, 404, "No confirmed operation receipt")
	case errors.Is(err, service.ErrChannelControlConflict):
		response.ErrorWithDetails(c, 409, "账号已被人工修改或控制权发生变化，请刷新后重新接管", "CHANNEL_CONTROL_CONFLICT", nil)
	case errors.Is(err, service.ErrChannelControlBlocked):
		response.ErrorWithDetails(c, 409, "账号状态、调度授权、证据或替代容量不满足执行条件", "CHANNEL_CONTROL_BLOCKED", nil)
	default:
		response.ErrorFrom(c, err)
	}
}

func (h *AccountHandler) ChannelManagerReceipt(c *gin.Context) {
	_, repo, ok := h.channelManager(c, false)
	if !ok {
		return
	}
	out, err := repo.ChannelControlReceipt(c.Request.Context(), c.Param("operation"), c.Query("owner"))
	if err != nil {
		channelManagerError(c, err)
		return
	}
	response.Success(c, out)
}

func (h *AccountHandler) ChannelManagerAccounts(c *gin.Context) {
	_, repo, ok := h.channelManager(c, false)
	if !ok {
		return
	}
	items, err := repo.ChannelControlList(c.Request.Context())
	if err != nil {
		channelManagerError(c, err)
		return
	}
	response.Success(c, gin.H{"version": 1, "enabled": os.Getenv("CHANNEL_MANAGER_CONTROL_ENABLED") == "true", "items": items, "paid_probes": false})
}

func (h *AccountHandler) ChannelManagerCommand(c *gin.Context) {
	_, repo, ok := h.channelManager(c, true)
	if !ok {
		return
	}
	var in service.ChannelControlCommand
	if !aiOpsDecode(c, &in, 16384) {
		return
	}
	out, err := repo.ChannelControlApply(c.Request.Context(), in, aiOpsActor(c))
	if err != nil {
		channelManagerError(c, err)
		return
	}
	response.Success(c, out)
}

func (h *AccountHandler) ChannelManagerCreate(c *gin.Context) {
	svc, repo, ok := h.channelManager(c, true)
	if !ok {
		return
	}
	var in service.ChannelControlCreate
	if !aiOpsDecode(c, &in, 32768) {
		return
	}
	if !service.ValidChannelControlID(in.OperationID) || !service.ValidChannelControlID(in.Owner) {
		response.BadRequest(c, "Invalid operation identity")
		return
	}
	// Use the same replay barrier as the ordinary administrator create endpoint.
	c.Request.Header.Set("Idempotency-Key", in.OperationID)
	result, err := executeAdminIdempotent(c, "admin.channel_manager.create", in, service.DefaultWriteIdempotencyTTL(), func(ctx context.Context) (any, error) {
		credentials := map[string]any{}
		extra := map[string]any{}
		if in.ProviderID > 0 {
			if h.providerCatalog == nil || !validProviderKeyID(in.ProviderKeyID) || in.APIKey != "" || in.BaseURL != "" {
				return nil, service.ErrChannelControlBlocked
			}
			resolved, binding, e := h.providerCatalog.resolveMatureProviderKey(ctx, in.ProviderID, in.ProviderKeyID, in.Platform)
			if e != nil {
				return nil, providerKeyError(e)
			}
			credentials = resolved
			extra[providerKeyBindingExtraKey] = binding
		} else {
			parsed, e := url.Parse(in.BaseURL)
			if e != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || strings.TrimSpace(in.APIKey) == "" || len(in.APIKey) > 8192 {
				return nil, service.ErrChannelControlBlocked
			}
			credentials["base_url"] = strings.TrimRight(in.BaseURL, "/")
			credentials["api_key"] = in.APIKey
		}
		id, e := svc.CreateChannelControlAccount(ctx, in, credentials, extra, aiOpsActor(c))
		if e != nil {
			return nil, e
		}
		items, e := repo.ChannelControlList(ctx)
		if e != nil {
			return nil, e
		}
		for _, a := range items {
			if a.ID == id {
				return a, nil
			}
		}
		return nil, service.ErrChannelControlConflict
	})
	if err != nil {
		channelManagerError(c, err)
		return
	}
	response.Success(c, result.Data)
}
