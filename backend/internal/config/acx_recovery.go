package config

import (
	"fmt"
	"net/url"
)

func validateACXRecoveryOrigins(origins []string) error {
	if len(origins) > 32 {
		return fmt.Errorf("gateway.acx_recovery_origins supports at most 32 origins")
	}
	for _, origin := range origins {
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
			return fmt.Errorf("gateway.acx_recovery_origins must contain exact HTTP origins without credentials, paths or queries")
		}
	}
	return nil
}
