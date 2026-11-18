CREATE TABLE catalogue_change_state (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    snapshot JSONB NOT NULL,
    checked_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE catalogue_changes (
    id BIGSERIAL PRIMARY KEY,
    group_id BIGINT NOT NULL,
    was_exclusive BOOLEAN NOT NULL,
    model TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('added','removed','price')),
    payload JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX catalogue_changes_group_id ON catalogue_changes(group_id, id DESC);
CREATE INDEX catalogue_changes_kind_id ON catalogue_changes(kind, id DESC);
CREATE TABLE catalogue_change_reads (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    through_id BIGINT NOT NULL DEFAULT 0 CHECK (through_id >= 0)
);
