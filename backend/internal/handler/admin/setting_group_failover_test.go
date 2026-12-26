//go:build unit

package admin

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGroupFailoverSettingMS94ActivationRejectionAndOmission(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{service.SettingKeySiteName: "Fixture"})
	get := func(want bool) {
		t.Helper()
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/settings", nil)
		h.GetSettings(c)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), `"api_key_group_failover_enabled":`+strconv.FormatBool(want))
	}
	get(false)
	// A new public enable must fail before any setting is persisted. Runtime
	// failover internals and their existing opt-in fixtures remain independently
	// tested; this assertion describes the mixed-release activation boundary.
	before := make(map[string]string, len(repo.values))
	for key, value := range repo.values {
		before[key] = value
	}
	rec := doUpdateSettings(t, h, map[string]any{"api_key_group_failover_enabled": true, "site_name": "must-not-write"}, nil)
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "MS94_COEXISTENCE_UPGRADE_REQUIRED")
	require.Equal(t, before, repo.values)

	rec = doUpdateSettings(t, h, map[string]any{"api_key_group_failover_enabled": false}, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "false", repo.values[service.SettingKeyAPIKeyGroupFailoverEnabled])
	rec = doUpdateSettings(t, h, map[string]any{"site_name": "Fixture"}, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "false", repo.values[service.SettingKeyAPIKeyGroupFailoverEnabled])
	get(false)
	rec = doUpdateSettings(t, h, map[string]any{"api_key_group_failover_enabled": "true"}, nil)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, "false", repo.values[service.SettingKeyAPIKeyGroupFailoverEnabled])
}
