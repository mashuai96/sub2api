//go:build unit

package repository

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestMS94SubsiteNewWritesRejectedWithoutSQL(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := &subsiteRepository{db: db}
	ctx := t.Context()
	zero, rate := 0.0, 1.5
	for _, tc := range []struct {
		name string
		call func() error
	}{
		{"authorize all", func() error { n, e := repo.AuthorizeGroups(ctx, 1, true, nil); require.Zero(t, n); return e }},
		{"authorize selected", func() error { n, e := repo.AuthorizeGroups(ctx, 1, false, []int64{7}); require.Zero(t, n); return e }},
		{"owner markup", func() error { return repo.SetOwnerMarkup(ctx, 1, 2, .2) }},
		{"owner override clears legacy prices", func() error {
			return repo.SetOwnerOverride(ctx, 1, 2, 7, service.SubsiteOwnerOverride{MarkupOverride: &zero})
		}},
		{"owner override reset", func() error { return repo.SetOwnerOverride(ctx, 1, 2, 7, service.SubsiteOwnerOverride{}) }},
		{"alternate site markup", func() error { return repo.SetMarkupRate(ctx, 1, 2, .2) }},
		{"personal rate", func() error { return repo.SetUserGroupRate(ctx, 1, 2, 7, &rate) }},
		{"personal rate reset", func() error { return repo.SetUserGroupRate(ctx, 1, 2, 7, nil) }},
		{"legacy endpoint with new markup", func() error {
			return repo.SetGroup(ctx, 1, 2, false, service.SubsiteGroup{GroupID: 7, MarkupOverride: &zero})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// No SQL expectation: even an attempted write would return a different
			// error and fail this assertion, rather than masquerading as a no-op.
			require.ErrorIs(t, tc.call(), service.ErrMS94Coexistence)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestMS94LegacySubsiteSellPriceUpdateStillAvailable(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := &subsiteRepository{db: db}
	mock.ExpectExec("UPDATE subsite_groups sg SET enabled").WithArgs(int64(1), int64(2), int64(7), true, "legacy", 1.5, nil).
		WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, repo.SetGroup(t.Context(), 1, 2, false, service.SubsiteGroup{
		GroupID: 7, Enabled: true, DisplayName: "legacy", PurchaseMultiplier: 1, SellMultiplier: 1.5,
	}))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRetainedSubsiteOwnerPricingSQL(t *testing.T) {
	// These direct private calls test the new implementation independently of
	// its public release boundary; no runtime flag can bypass that boundary.
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := &subsiteRepository{db: db}
	mock.ExpectExec("UPDATE subsites SET markup_rate").WithArgs(int64(1), int64(2), .2).
		WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, repo.setOwnerMarkup(t.Context(), 1, 2, .2))
	zero := 0.0
	mock.ExpectExec("UPDATE subsite_groups sg SET markup_override").WithArgs(int64(1), int64(2), int64(7), zero, nil).
		WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, repo.setOwnerOverride(t.Context(), 1, 2, 7, service.SubsiteOwnerOverride{MarkupOverride: &zero}))
	require.NoError(t, mock.ExpectationsWereMet())
}
