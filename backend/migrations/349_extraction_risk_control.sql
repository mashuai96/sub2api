-- Independent, reversible user risk actions. Existing key/group bindings and
-- billing tables are intentionally unchanged; old gateways ignore these tables.
CREATE TABLE IF NOT EXISTS extraction_risk_policy (
    id smallint PRIMARY KEY CHECK (id = 1),
    revision bigint NOT NULL DEFAULT 1,
    config jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS extraction_risk_users (
    user_id bigint PRIMARY KEY REFERENCES users(id),
    generation bigint NOT NULL DEFAULT 0,
    action jsonb,
    evidence jsonb NOT NULL DEFAULT '{}',
    candidate_at timestamptz,
    evaluated_at timestamptz,
    released_until timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS extraction_risk_events (
    id bigserial PRIMARY KEY,
    user_id bigint,
    actor_id bigint,
    kind varchar(40) NOT NULL,
    policy_revision bigint NOT NULL,
    details jsonb NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS extraction_risk_events_user_time ON extraction_risk_events(user_id, id DESC);
-- A missing Redis counter after an established budget day must fail closed.
CREATE TABLE IF NOT EXISTS extraction_risk_admissions (
    id uuid PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users(id),
    group_id bigint NOT NULL,
    target_group_id bigint NOT NULL DEFAULT 0,
    action_id text NOT NULL DEFAULT '',
    policy_revision bigint NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    reserved_output bigint NOT NULL DEFAULT 0,
    used_output bigint,
    dispatched boolean NOT NULL DEFAULT false,
    account_id bigint,
    outcome varchar(30) NOT NULL DEFAULT 'admitted'
);
CREATE INDEX IF NOT EXISTS extraction_risk_admissions_user_time ON extraction_risk_admissions(user_id, created_at);
CREATE INDEX IF NOT EXISTS extraction_risk_admissions_active ON extraction_risk_admissions(user_id) WHERE finished_at IS NULL;
