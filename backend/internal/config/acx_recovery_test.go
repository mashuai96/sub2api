package config

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestACXRecoveryOriginsRequireExactOrigins(t *testing.T) {
	for _, origin := range []string{"http://172.17.0.1:29008", "https://acx.example.invalid", "http://[::1]:29008/"} {
		require.NoError(t, validateACXRecoveryOrigins([]string{origin}))
	}
	for _, origin := range []string{"", "*", "http://", "https://user:pass@acx.invalid", "https://acx.invalid/v1", "https://acx.invalid?token=x", "https://acx.invalid#x", "file:///tmp/a"} {
		require.Error(t, validateACXRecoveryOrigins([]string{origin}), origin)
	}
	resetViperWithJWTSecret(t)
	t.Setenv("GATEWAY_ACX_RECOVERY_ORIGINS", "http://172.17.0.1:29008")
	cfg, err := Load()
	require.NoError(t, err)
	require.Equal(t, []string{"http://172.17.0.1:29008"}, cfg.Gateway.ACXRecoveryOrigins)
}
