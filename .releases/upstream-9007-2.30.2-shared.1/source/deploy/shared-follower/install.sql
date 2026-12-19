-- Execute once by an operator with ON_ERROR_STOP, never on service startup.
BEGIN;
SET LOCAL lock_timeout = '750ms';
SET LOCAL statement_timeout = '6s';
DO $$ BEGIN
 IF NOT pg_try_advisory_xact_lock(694208311321144027) THEN RAISE EXCEPTION 'migration in progress'; END IF;
 IF EXISTS (SELECT 1 FROM pg_trigger WHERE tgname='team_cancel_stale_requests') OR
    EXISTS (SELECT 1 FROM pg_constraint WHERE conname IN ('personal_transfer_bound','team_invitations_delivery_status_check')) THEN RAISE EXCEPTION 'unexpected existing constraints'; END IF;
 IF EXISTS (SELECT 1 FROM public.team_invitations) OR EXISTS (SELECT 1 FROM public.personal_transfer_leases) THEN RAISE EXCEPTION 'recheck active invitations or transfer leases'; END IF;
END $$;
CREATE SCHEMA upstream9007;
SET LOCAL search_path = upstream9007,public;

-- Source: 423_video_precharges.sql
-- One pre-dispatch intent per task. No prompt, credential or media URL here.
CREATE TABLE video_precharges (
    task_uuid UUID PRIMARY KEY REFERENCES public.video_task_history(id) ON DELETE RESTRICT,
    user_id BIGINT NOT NULL,
    api_key_id BIGINT NOT NULL,
    idempotency_hash TEXT,
    upstream_id VARCHAR(512),
    state TEXT NOT NULL CHECK (state IN ('reserved','sending','review','submitted','capture','refund','settled','refunded')),
    amount NUMERIC(20,8) NOT NULL CHECK (amount >= 0),
    event JSONB NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    due_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    key_windows TIMESTAMPTZ[],
    subscription_windows TIMESTAMPTZ[],
    platform_quota_id BIGINT,
    platform_windows TIMESTAMPTZ[],
    cache_dirty BOOLEAN NOT NULL DEFAULT true,
    final_at TIMESTAMPTZ,
    UNIQUE(user_id,api_key_id,idempotency_hash)
);
CREATE INDEX video_precharges_due ON video_precharges(due_at,task_uuid)
    WHERE state IN ('reserved','sending','submitted','capture','refund');

CREATE INDEX video_precharges_cache ON video_precharges(due_at,task_uuid) WHERE cache_dirty;


-- Source: 424_team_owner_pause.sql
-- Only an explicit pause made by an owner can be reversed from the team console.
-- Existing disabled teams retain their platform lock.
ALTER TABLE public.teams ADD COLUMN IF NOT EXISTS paused_by_owner boolean NOT NULL DEFAULT false;


-- Source: 425_team_member_policy.sql
-- Cumulative quotas remain the default. A monthly quota rolls on the first
-- settlement after 00:00 UTC on the first day. Reads must use the same period.
ALTER TABLE public.team_members
    ADD COLUMN IF NOT EXISTS quota_period text NOT NULL DEFAULT 'lifetime' CHECK (quota_period IN ('lifetime', 'monthly')),
    ADD COLUMN IF NOT EXISTS quota_month_start timestamptz NOT NULL DEFAULT (date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'),
    ADD COLUMN IF NOT EXISTS allowed_group_ids bigint[] NOT NULL DEFAULT '{}';

CREATE FUNCTION team_current_month() RETURNS timestamptz LANGUAGE sql STABLE AS $$
    SELECT date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'
$$;

CREATE FUNCTION team_quota_used(period_name text, month_start timestamptz, used numeric)
RETURNS numeric LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN period_name = 'monthly' AND month_start < team_current_month() THEN 0 ELSE used END
$$;

ALTER TABLE public.team_invitations
    ADD COLUMN IF NOT EXISTS quota_limit numeric(20,8) NOT NULL DEFAULT 0 CHECK (quota_limit >= 0),
    ADD COLUMN IF NOT EXISTS quota_period text NOT NULL DEFAULT 'lifetime' CHECK (quota_period IN ('lifetime', 'monthly')),
    ADD COLUMN IF NOT EXISTS allowed_group_ids bigint[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS delivery_status text NOT NULL DEFAULT 'not_requested'
        CHECK (delivery_status IN ('not_requested','unavailable','queued','submitted','failed','limited'));

-- A shared link can be used by many people. Each person gets one membership
-- per link, even after leaving. The old accepted_by field tracks only the last.
CREATE TABLE IF NOT EXISTS team_invitation_acceptances (
    invitation_id bigint NOT NULL REFERENCES team_invitations(id) ON DELETE CASCADE,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    member_id bigint REFERENCES team_members(id) ON DELETE SET NULL,
    accepted_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(invitation_id, user_id)
);


-- Source: 426_team_invitation_delivery.sql
CREATE INDEX IF NOT EXISTS idx_team_invites_mail_rate
    ON team_invitations (inviter_user_id, created_at DESC) WHERE delivery_status <> 'not_requested';


-- Source: 427_team_access_requests.sql
-- Bind each application to a membership, not only a user. Rejoining does not
-- restore an old grant. Only the resulting key ID may be retained here.
CREATE TABLE IF NOT EXISTS team_access_requests (
    id bigserial PRIMARY KEY,
    team_id bigint NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    member_id bigint NOT NULL REFERENCES team_members(id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('quota','key')),
    reason text NOT NULL CHECK (length(reason) BETWEEN 1 AND 500),
    base_quota numeric(20,8) NOT NULL DEFAULT 0,
    quota_period text NOT NULL CHECK (quota_period IN ('lifetime','monthly')),
    requested_quota numeric(20,8) NOT NULL DEFAULT 0,
    key_name text NOT NULL DEFAULT '',
    group_id bigint,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','cancelled','expired','claimed')),
    reviewer_id bigint REFERENCES users(id) ON DELETE SET NULL,
    review_note text NOT NULL DEFAULT '',
    key_id bigint REFERENCES api_keys(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL DEFAULT now() + interval '7 days',
    reviewed_at timestamptz,
    closed_at timestamptz,
    CHECK ((kind='quota' AND base_quota>0 AND requested_quota>base_quota AND group_id IS NULL)
        OR (kind='key' AND group_id IS NOT NULL AND length(key_name) BETWEEN 1 AND 100))
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_team_access_requests_open
    ON team_access_requests(member_id,kind)
    WHERE status='pending' OR (kind='key' AND status='approved');
CREATE INDEX IF NOT EXISTS idx_team_access_requests_team ON team_access_requests(team_id,id DESC);
CREATE INDEX IF NOT EXISTS idx_team_access_requests_member ON team_access_requests(member_id,id DESC);

-- Revoke unused approvals when the underlying policy changes. A quota review
-- marks the current request approved before applying the limit in the same tx.
CREATE FUNCTION team_cancel_stale_requests() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog,upstream9007,public AS $$
BEGIN
    IF NEW.status IS DISTINCT FROM OLD.status OR NEW.deleted_at IS DISTINCT FROM OLD.deleted_at
       OR NEW.role IS DISTINCT FROM OLD.role OR NEW.quota_period IS DISTINCT FROM OLD.quota_period
       OR NEW.quota_limit IS DISTINCT FROM OLD.quota_limit OR NEW.allowed_group_ids IS DISTINCT FROM OLD.allowed_group_ids THEN
        UPDATE upstream9007.team_access_requests SET status='cancelled', closed_at=now()
        WHERE member_id=NEW.id AND (status='pending' OR (kind='key' AND status='approved'))
          AND (NEW.status <> 'active' OR NEW.deleted_at IS NOT NULL OR NEW.role <> OLD.role
           OR (kind='quota' AND (NEW.quota_limit <> OLD.quota_limit OR NEW.quota_period <> OLD.quota_period))
           OR (kind='key' AND cardinality(NEW.allowed_group_ids)>0 AND NOT group_id=ANY(NEW.allowed_group_ids)));
    END IF;
    RETURN NEW;
END
$$;

CREATE TRIGGER team_cancel_stale_requests AFTER UPDATE OF status, deleted_at, role, quota_limit, quota_period, allowed_group_ids
    ON team_members FOR EACH ROW EXECUTE FUNCTION team_cancel_stale_requests();


-- Source: 428_team_activity.sql
-- Allow-listed, non-secret operation metadata is written in the business tx.
-- Keep numeric object IDs after a soft deletion for historical attribution.
CREATE TABLE IF NOT EXISTS team_activity (
    id bigserial PRIMARY KEY,
    team_id bigint NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    actor_user_id bigint NOT NULL,
    action varchar(40) NOT NULL,
    target_user_id bigint,
    object_id bigint,
    details jsonb NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_team_activity_time ON team_activity(team_id, id DESC);


-- Source: 429_team_deposit_reservations.sql
-- A NULL reservation means there is no proven upper bound. This includes
-- in-flight leases from older binaries. Age never authorizes a release.
ALTER TABLE public.personal_transfer_leases
    ADD COLUMN IF NOT EXISTS funding_state TEXT NOT NULL DEFAULT 'legacy'
        CHECK (funding_state IN ('legacy', 'active', 'bounded', 'review')),
    ADD COLUMN IF NOT EXISTS reserved_amount NUMERIC(20,8)
        CHECK (reserved_amount >= 0 AND reserved_amount < 'Infinity'::numeric),
    ADD CONSTRAINT personal_transfer_bound
        CHECK ((funding_state = 'bounded') = (reserved_amount IS NOT NULL));

-- Short-lived admission priority, only after an explicit, verified deposit.
-- No amount, credentials or instruction to execute a transfer lives here.
CREATE TABLE team_deposit_windows (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    token UUID NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);


-- Source: 431_catfk_orders.sql
CREATE TABLE IF NOT EXISTS catfk_orders (
    trade_no VARCHAR(128) PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    shop_url TEXT NOT NULL,
    goods_key VARCHAR(128) NOT NULL,
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    visitor_id VARCHAR(64) NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'paid', 'redeemed')),
    amount NUMERIC(24, 8) NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_checked_at TIMESTAMPTZ,
    redeemed_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS catfk_orders_reconcile_idx ON catfk_orders (shop_url, created_at)
    WHERE status IN ('pending', 'paid');


-- Source: 432_personal_transfer_review.sql
-- Additive. No release, backfill or monetary changes on upgrade. Correlation
-- fields are diagnostic only. A request can have multiple distinct charge IDs.
ALTER TABLE public.personal_transfer_leases
    ADD COLUMN origin_api_key_id BIGINT,
    ADD COLUMN origin_client_request_id UUID,
    ADD COLUMN origin_turn INTEGER;

-- A reviewed lease remains intact. A late billing event, a changed lease or a
-- revocation always takes priority over the operator's previous finding.
-- No cascading FK to leases: normal settlement can retire the original row.
CREATE TABLE personal_transfer_reviews (
    id BIGSERIAL PRIMARY KEY,
    batch_id UUID NOT NULL,
    user_id BIGINT NOT NULL,
    lease_id TEXT NOT NULL,
    lease_created_at TIMESTAMPTZ NOT NULL,
    reviewed_by BIGINT NOT NULL,
    reviewed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    reason TEXT NOT NULL CHECK (length(btrim(reason)) BETWEEN 1 AND 240),
    revoked_by BIGINT,
    revoked_at TIMESTAMPTZ,
    revoke_reason TEXT,
    CONSTRAINT personal_transfer_reviews_revocation CHECK (
      (revoked_at IS NULL AND revoked_by IS NULL AND revoke_reason IS NULL) OR
      (revoked_at IS NOT NULL AND revoked_by IS NOT NULL AND revoke_reason IS NOT NULL
       AND length(btrim(revoke_reason)) BETWEEN 1 AND 240)
    )
);

CREATE UNIQUE INDEX personal_transfer_review_current
    ON personal_transfer_reviews(user_id,lease_id,lease_created_at) WHERE revoked_at IS NULL;
CREATE INDEX personal_transfer_review_history ON personal_transfer_reviews(user_id,id DESC);
CREATE INDEX personal_transfer_review_batch ON personal_transfer_reviews(user_id,batch_id);


-- Source: 433_announcement_show_in_header.sql
ALTER TABLE public.announcements
    ADD COLUMN IF NOT EXISTS show_in_header BOOLEAN NOT NULL DEFAULT FALSE;


-- Source: 434_global_price_catalog.sql
-- One shared revision serializes manual edits, source checks and approvals on all gateways.
CREATE TABLE IF NOT EXISTS global_price_catalog (
    id smallint PRIMARY KEY CHECK (id = 1),
    revision bigint NOT NULL DEFAULT 0,
    source_url text NOT NULL DEFAULT '',
    check_minutes integer NOT NULL DEFAULT 0,
    active jsonb,
    manual jsonb NOT NULL DEFAULT '{}',
    pending jsonb,
    review_sources jsonb,
    active_hash text NOT NULL DEFAULT '',
    pending_hash text NOT NULL DEFAULT '',
    checked_at timestamptz,
    applied_at timestamptz,
    check_result text NOT NULL DEFAULT ''
);
INSERT INTO global_price_catalog (id) VALUES (1) ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS global_price_catalog_audit (
    revision bigint PRIMARY KEY,
    actor_id bigint NOT NULL,
    action text NOT NULL,
    changes jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

COMMIT;
