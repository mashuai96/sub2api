package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type plazaStatusSettings struct {
	service.SettingRepository
	auth bool
}

func (r plazaStatusSettings) GetValue(context.Context, string) (string, error) {
	return "", service.ErrSettingNotFound
}

func (r plazaStatusSettings) GetMultiple(context.Context, []string) (map[string]string, error) {
	values := map[string]string{service.SettingKeyModelPlazaEnabled: "true"}
	if r.auth {
		values[service.SettingKeyModelPlazaRequireAuth] = "true"
	}
	return values, nil
}

func TestPlazaStatusVisibilityModelDenyAndPublicRestriction(t *testing.T) {
	groups := []service.PlazaGroup{
		{ID: 1, Models: []service.PlazaModel{{Name: "wan-a", Platform: "openai"}, {Name: "hidden-model", Platform: "openai"}}},
		{ID: 2, IsExclusive: true, Models: []service.PlazaModel{{Name: "private", Platform: "openai"}}},
	}
	visible := filterPlazaVisibleGroups(groups, nil, false)
	visible = statusVisibleModels(visible, map[int64][]string{1: {"HIDDEN-*"}}, "zh")
	require.Len(t, visible, 1)
	require.Len(t, visible[0].Models, 1)
	require.Equal(t, "wan-a", visible[0].Models[0].Name)
	require.Empty(t, filterPlazaVisibleGroups(groups, map[int64]struct{}{}, true))
}

func TestPlazaStatusGateAndCacheHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, auth := range []bool{false, true} {
		h := NewModelPlazaHandler(service.NewModelPlazaService(plazaVaryChannelRepo{}, plazaVaryGroupRepo{}, nil, nil, nil, nil), nil, service.NewSettingService(plazaStatusSettings{auth: auth}, &config.Config{}))
		h.changes = &service.CatalogueChangesService{}
		h.status = service.NewPlazaStatusService(nil)
		r := gin.New()
		r.GET("/status", h.Status)
		for _, window := range []string{"1h", "24h", "bad"} {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/status?window="+window, nil))
			if auth {
				require.Equal(t, 401, w.Code)
				continue
			}
			if window == "bad" {
				require.Equal(t, 400, w.Code)
				continue
			}
			require.Equal(t, 200, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), `"groups":[]`)
			require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
			require.Contains(t, w.Header().Values("Vary"), "Authorization")
		}
	}
}
