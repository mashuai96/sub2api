//go:build integration

package repository

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/ent/apikey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestPlaygroundOwnerLockSerializesCreationAndRollsBack(t *testing.T) {
	ctx := context.Background()
	u := mustCreateUser(t, integrationEntClient, &service.User{Email: fmt.Sprintf("playground-%d@fixture.invalid", time.Now().UnixNano())})
	r := newAPIKeyRepositoryWithSQL(integrationEntClient, integrationDB)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			err := r.WithPlaygroundKeyLock(ctx, u.ID, func(txctx context.Context) error {
				count, err := clientFromContext(txctx, integrationEntClient).APIKey.Query().Where(apikey.UserIDEQ(u.ID)).Count(txctx)
				if err != nil || count > 0 {
					return err
				}
				return r.Create(txctx, &service.APIKey{UserID: u.ID, Name: "playground", Key: fmt.Sprintf("sk-playground-fixture-%d-%d", u.ID, i), Status: service.StatusActive})
			})
			require.NoError(t, err)
		}(i)
	}
	wg.Wait()
	count, err := r.CountByUserID(ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
	sentinel := errors.New("fixture rollback")
	err = r.WithPlaygroundKeyLock(ctx, u.ID, func(txctx context.Context) error {
		err := r.Create(txctx, &service.APIKey{UserID: u.ID, Name: "rollback", Key: fmt.Sprintf("sk-playground-rollback-%d", u.ID), Status: service.StatusActive})
		if err != nil {
			return err
		}
		return sentinel
	})
	require.ErrorIs(t, err, sentinel)
	count, err = r.CountByUserID(ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
}
