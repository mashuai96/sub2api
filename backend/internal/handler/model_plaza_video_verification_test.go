//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type plazaAdminVerificationRepo struct {
	service.SettingRepository
	calls int
	raw   string
}

func (r *plazaAdminVerificationRepo) GetValue(_ context.Context, key string) (string, error) {
	r.calls++
	if key != service.ModelPlazaVideoVerificationSetting {
		panic("unexpected setting")
	}
	return r.raw, nil
}

func TestModelPlazaVideoVerificationAdminOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, role string
		userID     int64
		want       bool
	}{
		{"anonymous", "", 0, false}, {"role alone", "admin", 0, false},
		{"user", "user", 2, false}, {"observer", "observer", 3, false},
		{"admin", "admin", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &plazaAdminVerificationRepo{raw: `[{"group_id":62,"platform":"openai","model":"tested","result":{"status":"passed","recorded_at":"2026-11-10T11:45:00Z","tested_at":"2026-11-10T11:00:00Z","task_id":"vidtask_evidence","note":"private acceptance evidence"}}]`}
			h := &ModelPlazaHandler{settingService: service.NewSettingService(repo, &config.Config{})}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("GET", "/api/v1/model-plaza", nil)
			if tc.userID > 0 {
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: tc.userID})
			}
			c.Set(string(middleware.ContextKeyUserRole), tc.role)
			groups := []modelPlazaGroup{
				{ID: 62, Models: []modelPlazaModel{{Name: "tested", Platform: "openai"}, {Name: "untested", Platform: "openai"}, {Name: "tested", Platform: "other"}}},
				{ID: 63, Models: []modelPlazaModel{{Name: "tested", Platform: "openai"}}},
			}
			h.attachAdminVideoVerifications(c, groups)
			b, err := json.Marshal(groups)
			require.NoError(t, err)
			if tc.want {
				require.Equal(t, 1, repo.calls)
				require.NotNil(t, groups[0].Models[0].AdminVideoVerification)
				require.Contains(t, string(b), "private acceptance evidence")
			} else {
				require.Zero(t, repo.calls, "non-admin requests must not load private records")
				require.NotContains(t, string(b), "admin_video_verification")
				require.NotContains(t, string(b), "private acceptance evidence")
			}
			require.Nil(t, groups[0].Models[1].AdminVideoVerification)
			require.Nil(t, groups[0].Models[2].AdminVideoVerification)
			require.Nil(t, groups[1].Models[0].AdminVideoVerification)
		})
	}
}
