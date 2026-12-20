package repository

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestCacheReadPolicySurvivesSchedulerProjection(t *testing.T) {
	extra := map[string]any{service.CacheReadPolicyEnabledKey: true, "cache_read_mode": "subtract",
		service.CacheReadExemptUserIDsKey: []int64{11},
		service.SmallInputGuardEnabledKey: true, service.SmallInputGuardThresholdKey: 500,
		"cache_read_ratio_percent": 70, "cache_read_ratio_jitter_percent": 5,
		"cache_read_multiplier_min": .9, "cache_read_multiplier_max": .98,
		"cache_read_subtract_min_percent": 10, "cache_read_subtract_max_percent": 30}
	projected := filterSchedulerExtra(extra)
	require.Equal(t, extra, projected)
	require.Equal(t, service.CacheReadPolicyFromExtra(extra), service.CacheReadPolicyFromExtra(projected))
	extra[service.CacheReadPolicyEnabledKey] = false
	require.False(t, service.CacheReadPolicyFromExtra(filterSchedulerExtra(extra)).Enabled)
}
