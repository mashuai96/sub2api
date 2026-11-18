-- Preserve the requested video quality beside resolution and actual seconds.
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS video_quality VARCHAR(64);
