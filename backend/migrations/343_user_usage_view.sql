CREATE TABLE IF NOT EXISTS user_usage_preferences (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    view_mode VARCHAR(20) NOT NULL CHECK (view_mode IN ('legacy_2_19_4', 'latest')),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
