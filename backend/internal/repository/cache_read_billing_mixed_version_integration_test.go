//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestCacheReadBillingOlderWriterPreservesFrozenMetadata(t *testing.T) {
	for _, mode := range []string{"audit_and_ttl", "ttl_only", "disabled", "mismatched_tokens", "mismatched_audit"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			repo, cmd, usage, _ := durableBillingFixture(t)
			usage.InputTokens, usage.CacheReadTokens = 3500, 6500
			if mode != "disabled" {
				usage.CacheCreation30mTokens, usage.CacheCreation12hTokens = 30, 120
			}
			if mode != "disabled" && mode != "ttl_only" {
				usage.CacheReadBilling = &service.CacheReadBillingAudit{Version: 1, EventID: cmd.RequestID,
					Policy:   service.CacheReadPolicy{Enabled: true, Mode: "cap", Cap: 65},
					Original: service.CacheReadTokenBuckets{Input: 2000, CacheRead: 8000},
					Billed:   service.CacheReadTokenBuckets{Input: 3500, CacheRead: 6500}}
			}
			require.NoError(t, repo.StageUsageBilling(ctx, &cmd, &usage))
			legacy := usage
			// An old consumer drops fields it cannot deserialize from the envelope.
			legacy.CacheReadBilling = nil
			legacy.CacheCreation30mTokens, legacy.CacheCreation12hTokens = 0, 0
			if mode == "mismatched_tokens" {
				legacy.InputTokens++
			}
			if mode == "mismatched_audit" {
				legacy.CacheReadBilling = &service.CacheReadBillingAudit{Version: 99}
			}
			err := execUsageLogInsertNoResult(ctx, repo.db, prepareUsageLogInsert(&legacy))
			if mode == "mismatched_tokens" || mode == "mismatched_audit" {
				require.ErrorContains(t, err, "immutable cache billing metadata mismatch")
				return
			}
			require.NoError(t, err)
			var audit []byte
			var a, b, input, cached int
			require.NoError(t, repo.db.QueryRowContext(ctx, `SELECT cache_read_billing,cache_creation_30m_tokens,
				cache_creation_12h_tokens,input_tokens,cache_read_tokens FROM usage_logs WHERE request_id=$1 AND api_key_id=$2`,
				cmd.RequestID, cmd.APIKeyID).Scan(&audit, &a, &b, &input, &cached))
			require.Equal(t, usage.CacheCreation30mTokens, a)
			require.Equal(t, usage.CacheCreation12hTokens, b)
			require.Equal(t, usage.InputTokens, input)
			require.Equal(t, usage.CacheReadTokens, cached)
			if usage.CacheReadBilling == nil {
				require.Empty(t, audit)
			} else {
				want, err := json.Marshal(usage.CacheReadBilling)
				require.NoError(t, err)
				require.JSONEq(t, string(want), string(audit))
			}
			var balance float64
			require.NoError(t, repo.db.QueryRowContext(ctx, "SELECT balance FROM users WHERE id=$1", cmd.UserID).Scan(&balance))
			require.Equal(t, 100.0, balance, "metadata preservation must not execute a monetary command")
		})
	}
}
