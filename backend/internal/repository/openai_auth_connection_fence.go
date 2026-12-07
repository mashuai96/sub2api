package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Policy and the selected grant share one statement snapshot. Only public
// policy fields are returned; credential ciphertext is not needed for fencing.
func (r *openAIOAuthReauthRepository) ReadAuthConnectionFence(ctx context.Context, accountID int64, connectionID string) (bool, *service.OpenAIAuthConnection, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	rows, closeRows, err := observedQuery(ctx, r.db, "sql_auth_send_fence", `SELECT
 EXISTS(SELECT 1 FROM openai_auth_connection_policies WHERE account_id=$1 AND enabled),
 (SELECT json_build_object('id',c.id,'account_id',c.account_id,'revision',c.revision,
 'status',c.status,'refresh_state',c.refresh_state,'capabilities',c.capabilities,
 'cooldown_until',c.cooldown_until) FROM openai_auth_connections c WHERE c.account_id=$1 AND c.id::text=$2)`, accountID, connectionID)
	if err != nil {
		return false, nil, err
	}
	defer closeRows()
	var managed bool
	var raw []byte
	if !rows.Next() {
		if rows.Err() != nil {
			return false, nil, rows.Err()
		}
		return false, nil, service.ErrAccountNotFound
	}
	if err := rows.Scan(&managed, &raw); err != nil {
		return false, nil, err
	}
	var connection *service.OpenAIAuthConnection
	if len(raw) != 0 {
		if err := json.Unmarshal(raw, &connection); err != nil {
			return false, nil, err
		}
	}
	if rows.Next() {
		return false, nil, errors.New("ambiguous authorization fence")
	}
	if err := rows.Err(); err != nil {
		return false, nil, err
	}
	return managed, connection, rows.Err()
}
