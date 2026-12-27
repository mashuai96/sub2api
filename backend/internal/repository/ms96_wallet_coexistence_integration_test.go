//go:build integration

package repository

import (
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestMS96PublicSubsiteBillingRetainsLegacySettlement(t *testing.T) {
	ctx := t.Context()
	db, client := newBillingAuditDatabase(t)
	owner := mustCreateUser(t, client, &service.User{Email: uuid.NewString() + "@example.com", PasswordHash: "hash", Balance: 20})
	buyer := mustCreateUser(t, client, &service.User{Email: uuid.NewString() + "@example.com", PasswordHash: "hash", Balance: 100})
	group := mustCreateGroup(t, client, &service.Group{Name: uuid.NewString(), Platform: service.PlatformOpenAI, RateMultiplier: 1})
	account := mustCreateAccount(t, client, &service.Account{Name: uuid.NewString(), Type: service.AccountTypeAPIKey, Platform: service.PlatformOpenAI})
	key := mustCreateApiKey(t, client, &service.APIKey{UserID: buyer.ID, GroupID: &group.ID, Key: "sk-" + uuid.NewString(), Name: "coexistence", Quota: 100})
	var site int64
	require.NoError(t, db.QueryRow("INSERT INTO subsites(owner_user_id,status,site_name) VALUES($1,'active','coexistence') RETURNING id", owner.ID).Scan(&site))
	_, err := db.Exec("UPDATE users SET subsite_id=$1 WHERE id=$2", site, buyer.ID)
	require.NoError(t, err)
	command := &service.UsageBillingCommand{RequestID: uuid.NewString(), UserID: buyer.ID, APIKeyID: key.ID, AccountID: account.ID, BalanceCost: 10, AgentPricing: &service.AgentBillingSnapshot{SubsiteID: &site, AgentUserID: owner.ID, GroupID: group.ID, CustomerCost: 10, BaseCost: 5, PurchaseAmount: 5, CommissionAmount: 5, PurchaseMultiplier: 1, SellMultiplier: 2}}
	billing := &usageBillingRepository{db: db}
	for _, first := range []bool{true, false} {
		result, err := billing.Apply(ctx, command)
		require.NoError(t, err)
		require.Equal(t, first, result.Applied)
	}
	var balance float64
	require.NoError(t, db.QueryRow("SELECT balance FROM users WHERE id=$1", buyer.ID).Scan(&balance))
	require.Equal(t, 90.0, balance)
	var count int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM agent_usage_settlements WHERE api_key_id=$1 AND request_id=$2 AND NOT wallet_managed AND commission_amount=5 AND settlement_status='pending'", key.ID, command.RequestID).Scan(&count))
	require.Equal(t, 1, count)
	require.NoError(t, db.QueryRow("SELECT count(*) FROM subsite_commission_ledger WHERE subsite_id=$1", site).Scan(&count))
	require.Zero(t, count, "new wallet must not double-account an old-writer-compatible settlement")
}
