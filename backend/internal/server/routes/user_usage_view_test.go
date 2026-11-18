//go:build unit

package routes

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type usageViewRouteUsers struct {
	service.UserRepository
	users map[int64]*service.User
	modes map[int64]string
	reads []int64
}

func (r *usageViewRouteUsers) GetByID(_ context.Context, id int64) (*service.User, error) {
	if u := r.users[id]; u != nil {
		return u, nil
	}
	return nil, service.ErrUserNotFound
}
func (*usageViewRouteUsers) GetUserAvatar(context.Context, int64) (*service.UserAvatar, error) {
	return nil, nil
}
func (*usageViewRouteUsers) UpdateUserLastActiveAt(context.Context, int64, time.Time) error {
	return nil
}
func (r *usageViewRouteUsers) GetUsageView(_ context.Context, id int64) (string, error) {
	r.reads = append(r.reads, id)
	if r.users[id] == nil {
		return "", service.ErrUserNotFound
	}
	if mode, ok := r.modes[id]; ok {
		return mode, nil
	}
	return service.UsageViewDefault, nil
}
func (r *usageViewRouteUsers) SetUsageView(_ context.Context, id int64, mode string) error {
	r.modes[id] = mode
	return nil
}

type usageViewRouteAdmin struct {
	service.AdminService
	users  *usageViewRouteUsers
	inputs []*service.UpdateUserInput
	ids    []int64
}

func (s *usageViewRouteAdmin) UpdateUser(_ context.Context, id int64, input *service.UpdateUserInput) (*service.User, error) {
	s.inputs = append(s.inputs, input)
	s.ids = append(s.ids, id)
	return s.users.users[id], nil
}

type usageViewRouteFixture struct {
	router   *gin.Engine
	users    *usageViewRouteUsers
	admin    *usageViewRouteAdmin
	tokens   map[int64]string
	key      string
	settings *usageViewRouteSettings
}

type usageViewRouteSettings struct {
	scopedRouteModelSettings
	values map[string]string
	writes int
}

func (r *usageViewRouteSettings) GetValue(_ context.Context, key string) (string, error) {
	if value, ok := r.values[key]; ok {
		return value, nil
	}
	return "", service.ErrSettingNotFound
}
func (r *usageViewRouteSettings) GetAll(context.Context) (map[string]string, error) {
	out := map[string]string{}
	for k, v := range r.values {
		out[k] = v
	}
	return out, nil
}
func (r *usageViewRouteSettings) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := map[string]string{}
	for _, k := range keys {
		if v, ok := r.values[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}
func (r *usageViewRouteSettings) SetMultiple(_ context.Context, values map[string]string) error {
	r.writes++
	for k, v := range values {
		r.values[k] = v
	}
	return nil
}

func newUsageViewRouteFixture(t *testing.T) *usageViewRouteFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	users := &usageViewRouteUsers{users: map[int64]*service.User{}, modes: map[int64]string{7: service.UsageViewLatest}}
	for id, role := range map[int64]string{1: service.RoleUser, 2: service.RoleObserver, 7: service.RoleUser, 9: service.RoleAdmin} {
		users.users[id] = &service.User{ID: id, Role: role, Status: service.StatusActive, TokenVersion: 1, ObserverGroupIDs: []int64{3}}
	}
	cfg := &config.Config{}
	cfg.JWT.Secret = "usage-view-test-secret-32bytes-long"
	cfg.JWT.AccessTokenExpireMinutes = 60
	auth := service.NewAuthService(nil, users, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil)
	settingsRepo := &usageViewRouteSettings{values: map[string]string{}}
	userService := service.NewUserService(users, settingsRepo, nil, nil)
	settings := service.NewSettingService(settingsRepo, cfg)
	settings.SetScopedAdminKeyRepository(&scopedRouteKeys{})
	var permissions []string
	for _, permission := range adminaccess.PermissionCatalog() {
		if permission.Scope == "global" {
			permissions = append(permissions, permission.ID)
		}
	}
	key, _, err := settings.CreateScopedAdminKey(context.Background(), service.ScopedAdminKeyInput{
		Name: "usage view fixture", Enabled: true, Policy: adminaccess.Policy{GlobalPermissions: permissions},
	}, 9)
	require.NoError(t, err)
	admin := &usageViewRouteAdmin{users: users}
	h := &handler.Handlers{
		User: handler.NewUserHandler(userService, nil, nil, nil, nil, nil),
		Admin: &handler.AdminHandlers{
			Account: &adminhandler.AccountHandler{},
			User:    adminhandler.NewUserHandler(admin, nil, nil, nil, nil, userService, nil),
			Setting: adminhandler.NewSettingHandler(settings, nil, nil, nil, nil, nil, nil),
		},
	}
	r := gin.New()
	audit := middleware.AuditLogMiddleware(func(c *gin.Context) { c.Next() })
	RegisterAdminRoutes(r.Group("/api/v1"), h, middleware.NewAdminAuthMiddleware(auth, userService, settings, nil), audit,
		middleware.StepUpAuthMiddleware(func(c *gin.Context) { c.Next() }), nil, nil)
	RegisterUserRoutes(r.Group("/api/v1"), h, middleware.NewJWTAuthMiddleware(auth, userService, nil, nil), audit, nil, nil)
	f := &usageViewRouteFixture{router: r, users: users, admin: admin, key: key, tokens: map[int64]string{}, settings: settingsRepo}
	for id, user := range users.users {
		f.tokens[id], err = auth.GenerateToken(context.Background(), user)
		require.NoError(t, err)
	}
	return f
}

func (f *usageViewRouteFixture) request(method, path, body, token, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		req.Header.Set("x-api-key", key)
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req)
	return w
}

func TestUsageViewRoutesAuthorization(t *testing.T) {
	f := newUsageViewRouteFixture(t)
	for _, actor := range []struct {
		name, token, key string
		status           int
	}{
		{"anonymous", "", "", 401},
		{"invalid token", "invalid", "", 401},
		{"user", f.tokens[1], "", 403},
		{"observer", f.tokens[2], "", 403},
		{"scoped key", "", f.key, 403},
		{"scoped key with admin JWT", f.tokens[9], f.key, 403},
	} {
		t.Run(actor.name, func(t *testing.T) {
			for _, route := range []struct{ method, path, body string }{
				{"GET", "/api/v1/admin/users/7/usage-view", ""},
				{"PUT", "/api/v1/admin/users/7", `{"usage_view":"latest","username":"changed"}`},
				{"PUT", "/api/v1/admin/users/7", `{"usage_view":"default"}`},
				{"GET", "/api/v1/admin/settings", ""},
				{"PUT", "/api/v1/admin/settings", `{"usage_view_default":"latest"}`},
			} {
				w := f.request(route.method, route.path, route.body, actor.token, actor.key)
				require.Equal(t, actor.status, w.Code, w.Body.String())
			}
		})
	}
	require.Empty(t, f.users.reads)
	require.Empty(t, f.admin.inputs)
	require.Zero(t, f.settings.writes)
	w := f.request("GET", "/api/v1/admin/users/7/usage-view", "", f.tokens[9], "")
	require.Equal(t, 200, w.Code, w.Body.String())
	var result struct {
		Data map[string]string `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
	require.Equal(t, map[string]string{"mode": service.UsageViewLatest, "effective_mode": service.UsageViewLatest, "default_mode": service.UsageViewLegacy}, result.Data)
	require.Equal(t, []int64{7}, f.users.reads)
	for _, id := range []int64{1, 2, 9} {
		w = f.request("GET", "/api/v1/user/usage-view?user_id=7", "", f.tokens[id], "")
		require.Equal(t, 200, w.Code, w.Body.String())
		require.Equal(t, id, f.users.reads[len(f.users.reads)-1])
		w = f.request("PUT", "/api/v1/user/usage-view", `{"mode":"latest","user_id":7}`, f.tokens[id], "")
		require.Equal(t, 403, w.Code, w.Body.String())
	}
	for _, method := range []string{"GET", "PUT"} {
		require.Equal(t, 401, f.request(method, "/api/v1/user/usage-view", `{"mode":"latest"}`, "", "").Code)
	}
	require.Equal(t, map[int64]string{7: service.UsageViewLatest}, f.users.modes)
}

func TestAdminUsageViewUpdateContract(t *testing.T) {
	f := newUsageViewRouteFixture(t)
	for _, value := range []string{`null`, `""`, `"other"`, `"LATEST"`, `" latest "`, `42`, `true`, `[]`, `{}`} {
		t.Run(value, func(t *testing.T) {
			body := `{"username":"must not change","usage_view":` + value + `}`
			w := f.request("PUT", "/api/v1/admin/users/7", body, f.tokens[9], "")
			require.Equal(t, 400, w.Code, w.Body.String())
			require.Empty(t, f.admin.inputs, "invalid mode must not reach the update service")
		})
	}
	for _, body := range []string{`{"username":"renamed"}`, `{"usage_view":"legacy_2_19_4"}`, `{"username":"renamed","usage_view":"latest","user_id":1}`, `{"usage_view":"default"}`} {
		w := f.request("PUT", "/api/v1/admin/users/7", body, f.tokens[9], "")
		require.Equal(t, 200, w.Code, w.Body.String())
	}
	require.Len(t, f.admin.inputs, 4)
	require.Equal(t, []int64{7, 7, 7, 7}, f.admin.ids)
	require.Nil(t, f.admin.inputs[0].UsageView)
	require.Equal(t, service.UsageViewLegacy, *f.admin.inputs[1].UsageView)
	require.Equal(t, service.UsageViewLatest, *f.admin.inputs[2].UsageView)
	require.Equal(t, service.UsageViewDefault, *f.admin.inputs[3].UsageView)
	require.Equal(t, "renamed", *f.admin.inputs[2].Username)
	for path, status := range map[string]int{"0": 400, "-1": 400, "bad": 400, "9223372036854775808": 400, "99": 404} {
		w := f.request("GET", "/api/v1/admin/users/"+path+"/usage-view", "", f.tokens[9], "")
		require.Equal(t, status, w.Code, w.Body.String())
	}
}

func TestUsageViewRoutesGlobalDefaultResolution(t *testing.T) {
	f := newUsageViewRouteFixture(t)
	f.users.modes[2] = service.UsageViewLegacy
	for _, global := range []string{service.UsageViewLatest, service.UsageViewLegacy} {
		w := f.request("PUT", "/api/v1/admin/settings", `{"usage_view_default":"`+global+`"}`, f.tokens[9], "")
		require.Equal(t, 200, w.Code, w.Body.String())
		for _, tc := range []struct{ path, token, mode, effective string }{
			{"/api/v1/admin/users/1/usage-view", f.tokens[9], service.UsageViewDefault, global},
			{"/api/v1/user/usage-view?user_id=7", f.tokens[1], service.UsageViewDefault, global},
			{"/api/v1/admin/users/2/usage-view", f.tokens[9], service.UsageViewLegacy, service.UsageViewLegacy},
			{"/api/v1/user/usage-view", f.tokens[7], service.UsageViewLatest, service.UsageViewLatest},
		} {
			w = f.request("GET", tc.path, "", tc.token, "")
			require.Equal(t, 200, w.Code, w.Body.String())
			var result struct {
				Data map[string]string `json:"data"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
			require.Equal(t, map[string]string{"mode": tc.mode, "effective_mode": tc.effective, "default_mode": global}, result.Data)
		}
	}
	require.Equal(t, map[int64]string{2: service.UsageViewLegacy, 7: service.UsageViewLatest}, f.users.modes)
}
