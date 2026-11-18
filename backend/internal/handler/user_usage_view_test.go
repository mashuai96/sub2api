package handler

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type usagePreferenceStub struct {
	service.UserRepository
	modes map[int64]string
}

func (r *usagePreferenceStub) GetUsageView(_ context.Context, id int64) (string, error) {
	if mode, ok := r.modes[id]; ok {
		return mode, nil
	}
	return service.UsageViewDefault, nil
}
func (r *usagePreferenceStub) SetUsageView(_ context.Context, id int64, mode string) error {
	r.modes[id] = mode
	return nil
}

func TestUserUsageViewOwnershipAndWriteDenied(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &usagePreferenceStub{modes: map[int64]string{1: service.UsageViewLatest, 2: service.UsageViewLegacy}}
	h := &UserHandler{userService: service.NewUserService(repo, nil, nil, nil)}
	call := func(method, body string, userID int64) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		if userID > 0 {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: userID})
		}
		c.Request = httptest.NewRequest(method, "/api/v1/user/usage-view?user_id=2", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		if method == http.MethodGet {
			h.GetUsageView(c)
		} else {
			h.SetUsageView(c)
		}
		return w
	}
	require.Equal(t, 401, call(http.MethodGet, "", 0).Code)
	require.Equal(t, 401, call(http.MethodPut, `{"mode":"latest"}`, 0).Code)
	require.Contains(t, call(http.MethodGet, "", 1).Body.String(), service.UsageViewLatest)
	for _, body := range []string{`{}`, `{"mode":null}`, `{"mode":"other"}`, `{"mode":1}`, `{"mode":"latest","user_id":2}`, `{"mode":"legacy_2_19_4"}`} {
		require.Equal(t, 403, call(http.MethodPut, body, 1).Code)
		require.Equal(t, map[int64]string{1: service.UsageViewLatest, 2: service.UsageViewLegacy}, repo.modes)
	}
}
