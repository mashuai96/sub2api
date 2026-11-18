-- Bounded public status queries over task creation cohorts; no task mutations.
CREATE INDEX IF NOT EXISTS idx_video_tasks_group_created ON video_tasks(group_id, created_at);
