-- Key-specific evidence and durable pins; no key secrets or billing changes.
CREATE TABLE IF NOT EXISTS extraction_risk_keys (
    api_key_id bigint PRIMARY KEY REFERENCES api_keys(id),
    user_id bigint NOT NULL REFERENCES users(id),
    generation bigint NOT NULL DEFAULT 0,
    action jsonb,
    evidence jsonb NOT NULL DEFAULT '{}',
    candidate_at timestamptz,
    evaluated_at timestamptz,
    released_until timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS extraction_risk_keys_user ON extraction_risk_keys(user_id);
