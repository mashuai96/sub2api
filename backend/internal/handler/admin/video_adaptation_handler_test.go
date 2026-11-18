package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type videoAdaptationHandlerStore struct {
	service.SettingRepository
	raw string
}

func (r *videoAdaptationHandlerStore) GetValue(context.Context, string) (string, error) {
	if r.raw == "" {
		return "", service.ErrSettingNotFound
	}
	return r.raw, nil
}
func (r *videoAdaptationHandlerStore) CompareAndSetVideoAdaptations(_ context.Context, next, old string) error {
	if r.raw != old {
		return service.ErrVideoAdaptationConflict
	}
	r.raw = next
	return nil
}
func TestVideoAdaptationHandlerValidatesAndRejectsStaleWrites(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &videoAdaptationHandlerStore{}
	svc := service.NewSettingService(repo, nil)
	h := NewVideoAdaptationHandler(svc, func(context.Context) ([]service.VideoAdaptationAccount, error) {
		return []service.VideoAdaptationAccount{}, nil
	})
	r := gin.New()
	r.GET("/rules", h.Get)
	r.PUT("/rules", h.Save)
	catalog, err := svc.GetVideoAdaptations(context.Background())
	require.NoError(t, err)
	catalog.Sources = []service.VideoAdaptationSource{{ID: "s1", Name: "Source", BaseURL: "https://video.invalid", Protocol: service.VideoProtocolOpenAIVideo, Profiles: []service.VideoModelCapability{{Model: "m"}}}}
	request := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/rules", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w
	}
	b, _ := json.Marshal(catalog)
	require.Equal(t, 200, request(string(b)).Code)
	require.Equal(t, 409, request(string(b)).Code)
	require.Equal(t, 400, request(`{"sources":[],"unknown":"ignored?"}`).Code)
	require.Equal(t, 400, request(string(b)+`{}`).Code)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/rules", nil))
	require.Equal(t, 200, w.Code)
	require.NotContains(t, w.Body.String(), "api_key")
}
