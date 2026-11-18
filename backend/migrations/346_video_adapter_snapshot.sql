ALTER TABLE video_tasks ADD COLUMN IF NOT EXISTS adapter_snapshot JSONB;
ALTER TABLE video_tasks ADD COLUMN IF NOT EXISTS translation_trace JSONB;
