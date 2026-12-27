//go:build unit

package repository

import (
	"context"
	"database/sql"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestMS96SubsiteWalletWritesRejectedBeforeSQL(t *testing.T) {
	repo := &subsiteRepository{}
	require.ErrorIs(t, repo.ConfigureUpstream(context.Background(), 1, "self", 2), service.ErrMS94Coexistence)
	require.ErrorIs(t, repo.CreateUpstreamGroup(context.Background(), 1, 2, 3, "self"), service.ErrMS94Coexistence)
	_, err := repo.CommissionAction(context.Background(), 1, 2, service.CommissionAction{Source: "transfer_balance", Amount: "1", Operation: "operation-123"})
	require.ErrorIs(t, err, service.ErrMS94Coexistence)
}

func TestMS96SubsitePublicSettlementKeepsOldWriterProtocol(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	mock.ExpectBegin()
	tx, err := db.BeginTx(context.Background(), &sql.TxOptions{})
	require.NoError(t, err)
	site := int64(5)
	command := &service.UsageBillingCommand{RequestID: "ms96-settlement", APIKeyID: 2, UserID: 3, BalanceCost: 10,
		AgentPricing: &service.AgentBillingSnapshot{AgentUserID: 4, GroupID: 6, CustomerCost: 10,
			PurchaseMultiplier: 1, SellMultiplier: 2, BaseCost: 5, PurchaseAmount: 5, CommissionAmount: 5, SubsiteID: &site}}
	query := "INSERT INTO agent_usage_settlements(request_id,api_key_id,user_id,agent_user_id,group_id, actual_cost,purchase_multiplier,sell_multiplier,base_cost,purchase_amount,commission_amount,subsite_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)"
	mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs("ms96-settlement", int64(2), int64(3), int64(4), int64(6), 10.0, 1.0, 2.0, 5.0, 5.0, 5.0, int64(5)).WillReturnResult(sqlmock.NewResult(7, 1))
	require.NoError(t, insertAgentSettlement(context.Background(), tx, command, decimal.Zero))
	mock.ExpectCommit()
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}
