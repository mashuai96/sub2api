//go:build unit

package service

import (
	"context"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestAdminUserUsageViewRejectsInvalidBeforeAnyRepositoryAccess(t *testing.T) {
	for _, mode := range []string{"", "invalid", "LATEST", " latest ", "2.19.4"} {
		t.Run(mode, func(t *testing.T) {
			name := "must not change"
			// No dependencies: validation must finish before any reads or edits.
			svc := &adminServiceImpl{}
			updated, err := svc.UpdateUser(context.Background(), 7, &UpdateUserInput{
				Username: &name, Email: "changed@fixture.invalid", UsageView: &mode,
				Role: RoleObserver, ObserverSetup: &ObserverSetupOptions{GrantResources: true},
			})
			require.Nil(t, updated)
			require.Equal(t, "INVALID_USAGE_VIEW", infraerrors.Reason(err))
		})
	}
}

func TestAdminUserUsageViewRequiresTransactionalStore(t *testing.T) {
	mode := UsageViewLatest
	svc := &adminServiceImpl{}
	updated, err := svc.UpdateUser(context.Background(), 7, &UpdateUserInput{UsageView: &mode})
	require.Nil(t, updated)
	require.ErrorIs(t, err, ErrServiceUnavailable)
}
