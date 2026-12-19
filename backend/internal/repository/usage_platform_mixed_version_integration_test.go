//go:build integration

package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUsagePlatformMixedVersionSnapshot(t *testing.T) {
	for _, mode := range []string{"old_writer", "new_writer", "mismatch", "customer_mismatch", "legacy_event"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			repo, command, usage, _ := durableBillingFixture(t)
			usage.Platform = "qwen"
			usage.CustomerCostDetails = &service.CustomerCostDetails{Version: 1, FreeFast: true, Multiplier: 1}
			usage.InputTokens, usage.CacheReadTokens = 3500, 6500
			usage.CacheReadBilling = &service.CacheReadBillingAudit{
				Version: 1, EventID: command.RequestID,
				Policy:   service.CacheReadPolicy{Enabled: true, Mode: "cap", Cap: 65},
				Original: service.CacheReadTokenBuckets{Input: 2000, CacheRead: 8000},
				Billed:   service.CacheReadTokenBuckets{Input: 3500, CacheRead: 6500},
			}
			if mode == "legacy_event" {
				usage.Platform = ""
				usage.CustomerCostDetails = nil
			}
			require.NoError(t, repo.StageUsageBilling(ctx, &command, &usage))
			written := usage
			if mode == "old_writer" {
				written.Platform, written.CacheReadBilling = "", nil
				written.CustomerCostDetails = nil
			}
			if mode == "mismatch" {
				written.Platform = "openai"
			}
			if mode == "customer_mismatch" {
				written.CustomerCostDetails = &service.CustomerCostDetails{Version: 1, FreeFast: true, Multiplier: 2}
			}
			err := execUsageLogInsertNoResult(ctx, repo.db, prepareUsageLogInsert(&written))
			if mode == "mismatch" {
				require.ErrorContains(t, err, "immutable usage platform metadata mismatch")
			} else if mode == "customer_mismatch" {
				require.ErrorContains(t, err, "immutable customer cost metadata mismatch")
			} else {
				require.NoError(t, err)
				var platform sql.NullString
				var input, cached int
				var audit bool
				require.NoError(t, repo.db.QueryRowContext(ctx,
					"SELECT platform,input_tokens,cache_read_tokens,cache_read_billing IS NOT NULL FROM usage_logs WHERE request_id=$1 AND api_key_id=$2",
					command.RequestID, command.APIKeyID).Scan(&platform, &input, &cached, &audit))
				require.Equal(t, usage.Platform, platform.String)
				require.Equal(t, mode != "legacy_event", platform.Valid)
				require.Equal(t, usage.InputTokens, input)
				require.Equal(t, usage.CacheReadTokens, cached)
				require.True(t, audit)
				var customer []byte
				require.NoError(t, repo.db.QueryRowContext(ctx,
					"SELECT customer_cost_details FROM usage_logs WHERE request_id=$1 AND api_key_id=$2",
					command.RequestID, command.APIKeyID).Scan(&customer))
				if usage.CustomerCostDetails == nil {
					require.Empty(t, customer)
				} else {
					expected, err := json.Marshal(usage.CustomerCostDetails)
					require.NoError(t, err)
					require.JSONEq(t, string(expected), string(customer))
				}
			}
			var balance float64
			require.NoError(t, repo.db.QueryRowContext(ctx, "SELECT balance FROM users WHERE id=$1", command.UserID).Scan(&balance))
			require.Equal(t, 100.0, balance, "metadata compatibility must not execute a charge")
		})
	}
}
