package handler

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *ModelPlazaHandler) Status(c *gin.Context) {
	portal,err:=h.settingService.GetVideoPortal(c.Request.Context())
	if err!=nil{response.ErrorFrom(c,err);return};if !portal.StatusEnabled{response.NotFound(c,"Channel status is disabled");return}
	if h.status == nil {
		response.NotFound(c, "Channel status is unavailable")
		return
	}
	a, ok := h.catalogueAccess(c)
	if !ok {
		return
	}
	minutes := 60
	switch c.DefaultQuery("window", "1h") {
	case "1h":
	case "24h":
		minutes = 1440
	default:
		response.BadRequest(c, "Invalid status window")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	groups, err := h.plazaService.ListGroups(ctx)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	var allowed map[int64]struct{}
	if a.UserID > 0 {
		allowed = map[int64]struct{}{}
		for _, id := range a.AllowedGroups {
			allowed[id] = struct{}{}
		}
	}
	visible := filterPlazaVisibleGroups(groups, allowed, a.RestrictPublic)
	visible = statusVisibleModels(visible, a.Denied, c.GetHeader("Accept-Language"))
	out, err := h.status.Status(ctx, visible, time.Now().UTC(), minutes)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Writer.Header().Add("Vary", "Authorization")
	c.Writer.Header().Add("Vary", "Accept-Language")
	response.Success(c, out)
}

func statusVisibleModels(visible []service.PlazaGroup, denied map[int64][]string, language string) []service.PlazaGroup {
	// Use the same model-denial matcher as prices. Only its whitelisted models
	// participate in totals, so hidden models cannot leak through aggregate counts.
	for i := range visible {
		g := &visible[i]
		dto := toModelPlazaGroupDTO(g, nil, denied[g.ID])
		names := map[string]bool{}
		for _, m := range dto.Models {
			names[m.Platform+"\x00"+m.Name] = true
		}
		models := []service.PlazaModel{}
		for _, m := range g.Models {
			if names[m.Platform+"\x00"+m.Name] {
				models = append(models, m)
			}
		}
		g.Models = models
		g.Name, g.Description = g.I18n.Localize(language, g.Name, g.Description)
	}
	return visible
}
