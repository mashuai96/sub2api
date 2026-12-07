-- Explicit, independently revocable ownership for the channel manager.
-- No account is opted in by this migration. Financial data is unaffected.
CREATE TABLE IF NOT EXISTS channel_manager_controls (
 account_id BIGINT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
 owner UUID NOT NULL,
 mode TEXT NOT NULL CHECK(mode IN ('manual','auto')),
 expected_revision BIGINT NOT NULL,
 baseline_priority INTEGER NOT NULL,
 lease_until TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 last_adjusted_at TIMESTAMPTZ,
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS channel_manager_commands (
 operation_id UUID PRIMARY KEY,
 owner UUID NOT NULL,
 account_id BIGINT NOT NULL,
 action TEXT NOT NULL,
 request_hash TEXT NOT NULL,
 result JSONB NOT NULL,
 actor_id BIGINT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS channel_manager_commands_account_time
 ON channel_manager_commands(account_id,created_at DESC);
