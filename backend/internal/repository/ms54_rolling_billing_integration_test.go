//go:build integration

package repository

import (
	"context"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestMS54DirectAndMS53StagedClaimsShareOneDebit(t *testing.T) {
	for _, directFirst := range []bool{false, true} {
		t.Run(map[bool]string{true: "direct_first", false: "staged_first"}[directFirst], func(t *testing.T) {
			ctx := context.Background()
			repo, cmd, usage, _ := durableBillingFixture(t)
			key := service.UsageBillingEventKey{RequestID: cmd.RequestID, APIKeyID: cmd.APIKeyID}
			if directFirst {
				_, err := repo.ApplyUsage(ctx, &cmd, &usage)
				require.NoError(t, err)
			}
			require.NoError(t, repo.StageUsageBilling(ctx, &cmd, &usage))
			var wg sync.WaitGroup
			errs := make(chan error, 2)
			wg.Add(2)
			go func() {
				defer wg.Done()
				localCmd, localUsage := cmd, usage
				_, err := repo.ApplyUsage(ctx, &localCmd, &localUsage)
				errs <- err
			}()
			go func() {
				defer wg.Done()
				_, err := repo.ApplyStagedUsageBilling(ctx, key)
				errs <- err
			}()
			wg.Wait()
			close(errs)
			for err := range errs {
				require.NoError(t, err)
			}
			var balance string
			var count int
			require.NoError(t, repo.db.QueryRowContext(ctx, "SELECT balance::text FROM users WHERE id=$1", cmd.UserID).Scan(&balance))
			require.Equal(t, "99.00000000", balance)
			require.NoError(t, repo.db.QueryRowContext(ctx, "SELECT count(*) FROM usage_logs WHERE request_id=$1 AND api_key_id=$2", cmd.RequestID, cmd.APIKeyID).Scan(&count))
			require.Equal(t, 1, count)
		})
	}
}
