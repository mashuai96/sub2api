-- Durable billing snapshots, recovery leases and worker scheduling.
ALTER TABLE groups ADD COLUMN IF NOT EXISTS video_price_rules JSONB NOT NULL DEFAULT '[]';
ALTER TABLE video_tasks ADD COLUMN IF NOT EXISTS billing_snapshot JSONB;
ALTER TABLE video_tasks ADD COLUMN IF NOT EXISTS settlement JSONB;
ALTER TABLE video_tasks ADD COLUMN IF NOT EXISTS upstream_response JSONB;
ALTER TABLE video_tasks ADD COLUMN IF NOT EXISTS claim_token TEXT;
ALTER TABLE video_tasks ADD COLUMN IF NOT EXISTS last_polled_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS idx_video_tasks_worker ON video_tasks (last_polled_at NULLS FIRST, id)
    WHERE status IN ('queued', 'processing') OR (status = 'failed' AND upstream_video_url IS NOT NULL);
