-- Optional group-scoped observation. No request/response bodies or credentials.
-- Historical billing, accounts and existing backup table allowlists stay intact.
CREATE TABLE IF NOT EXISTS upstream_response_events (
 id BIGSERIAL PRIMARY KEY,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 request_id VARCHAR(128) NOT NULL,
 group_id BIGINT NOT NULL,
 account_id BIGINT NOT NULL DEFAULT 0,
 model VARCHAR(200) NOT NULL DEFAULT '',
 protocol VARCHAR(32) NOT NULL,
 kind VARCHAR(32) NOT NULL,
 reason VARCHAR(128) NOT NULL,
 http_status SMALLINT NOT NULL,
 streaming BOOLEAN NOT NULL DEFAULT FALSE,
 UNIQUE(request_id,kind)
);
CREATE INDEX IF NOT EXISTS upstream_response_events_time ON upstream_response_events(created_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS upstream_response_events_group_time ON upstream_response_events(group_id,created_at DESC,id DESC);
