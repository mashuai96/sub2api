//go:build unit

package admin

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func usageViewSettingsResponse(t *testing.T, rec *httptest.ResponseRecorder) map[string]json.RawMessage {
	t.Helper()
	require.Equal(t, 200, rec.Code, rec.Body.String())
	var result struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	return result.Data
}

func TestUsageViewDefaultSettingsRoundTripAndOmission(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{service.SettingKeySMTPPassword: "fixture-private-secret"})
	get := func() map[string]json.RawMessage {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("GET", "/api/v1/admin/settings", nil)
		h.GetSettings(c)
		require.NotContains(t, rec.Body.String(), "fixture-private-secret")
		return usageViewSettingsResponse(t, rec)
	}
	require.JSONEq(t, `"legacy_2_19_4"`, string(get()["usage_view_default"]))
	require.NotContains(t, repo.values, service.SettingKeyUsageViewDefault)
	rec := doUpdateSettings(t, h, map[string]any{"site_name": "changed"}, nil)
	usageViewSettingsResponse(t, rec)
	require.NotContains(t, repo.lastUpdates, service.SettingKeyUsageViewDefault)
	require.NotContains(t, repo.values, service.SettingKeyUsageViewDefault)
	for _, mode := range []string{service.UsageViewLatest, service.UsageViewLegacy} {
		rec = doUpdateSettings(t, h, map[string]any{"usage_view_default": mode}, nil)
		data := usageViewSettingsResponse(t, rec)
		require.JSONEq(t, `"`+mode+`"`, string(data["usage_view_default"]))
		require.Equal(t, mode, repo.values[service.SettingKeyUsageViewDefault])
		require.Equal(t, "changed", repo.values[service.SettingKeySiteName])
		require.JSONEq(t, `"`+mode+`"`, string(get()["usage_view_default"]))
		rec = doUpdateSettings(t, h, map[string]any{"site_name": "changed"}, nil)
		usageViewSettingsResponse(t, rec)
		require.NotContains(t, repo.lastUpdates, service.SettingKeyUsageViewDefault)
		require.Equal(t, mode, repo.values[service.SettingKeyUsageViewDefault])
	}
}

func TestUsageViewDefaultSettingsRejectsInvalidBeforeOtherEdits(t *testing.T) {
	for _, value := range []any{nil, "", "default", "other", "LATEST", " latest ", 1, true, []any{}, map[string]any{}} {
		raw, err := json.Marshal(value)
		require.NoError(t, err)
		t.Run(string(raw), func(t *testing.T) {
			h, repo := newStepUpSwitchTestHandler(t, map[string]string{
				service.SettingKeyUsageViewDefault: service.UsageViewLatest, service.SettingKeySiteName: "unchanged",
			})
			rec := doUpdateSettings(t, h, map[string]any{"usage_view_default": value, "site_name": "must not change"}, nil)
			require.Equal(t, 400, rec.Code, rec.Body.String())
			require.Nil(t, repo.lastUpdates)
			require.Equal(t, service.UsageViewLatest, repo.values[service.SettingKeyUsageViewDefault])
			require.Equal(t, "unchanged", repo.values[service.SettingKeySiteName])
		})
	}
}
