package admin

import (
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestLoginRechargeExemptionUnrelatedSavePreservesOptIn(t *testing.T) {
	const key = service.SettingKeyTurnstileLoginExemptThreshold
	for _, stored := range []string{"", "0", "200"} {
		t.Run("stored_"+stored, func(t *testing.T) {
			values := map[string]string{}
			if stored != "" {
				values[key] = stored
			}
			h, repo := newStepUpSwitchTestHandler(t, values)
			rec := doUpdateSettings(t, h, map[string]any{"site_name": "Unrelated edit"}, nil)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.NotContains(t, repo.lastUpdates, key)
			if stored == "" {
				require.NotContains(t, repo.values, key, "an old client must not materialize an exemption")
				require.Zero(t, gjson.GetBytes(rec.Body.Bytes(), "data."+key).Float())
			} else {
				require.Equal(t, stored, repo.values[key])
			}
		})
	}
}

func TestLoginRechargeExemptionExplicitOptInAndDisable(t *testing.T) {
	const key = service.SettingKeyTurnstileLoginExemptThreshold
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{})
	for _, threshold := range []float64{200, 0} {
		rec := doUpdateSettings(t, h, map[string]any{key: threshold}, nil)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Contains(t, repo.lastUpdates, key)
		require.Equal(t, threshold, gjson.GetBytes(rec.Body.Bytes(), "data."+key).Float())
	}
	require.Equal(t, "0", repo.values[key])
}
