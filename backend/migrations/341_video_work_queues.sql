ALTER TABLE video_tasks ADD COLUMN IF NOT EXISTS work_phase TEXT NOT NULL DEFAULT 'poll';
ALTER TABLE video_tasks ADD COLUMN IF NOT EXISTS retry_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE video_tasks ADD COLUMN IF NOT EXISTS next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
ALTER TABLE video_tasks ADD COLUMN IF NOT EXISTS work_error TEXT NOT NULL DEFAULT '';

UPDATE video_tasks SET work_phase=CASE
  WHEN settlement IS NOT NULL THEN 'settlement'
  WHEN upstream_video_url IS NOT NULL THEN 'storage'
  WHEN status='processing' AND provider_task_id='' THEN 'review'
  ELSE 'poll' END;
CREATE INDEX IF NOT EXISTS idx_video_work_queue ON video_tasks(work_phase,next_attempt_at,id)
  WHERE status IN ('queued','processing','failed');

CREATE TABLE IF NOT EXISTS video_task_actions (
  id BIGSERIAL PRIMARY KEY,
  task_id TEXT NOT NULL REFERENCES video_tasks(task_id),
  actor_id BIGINT NOT NULL,
  action TEXT NOT NULL,
  reason TEXT NOT NULL,
  provider_task_id TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_video_task_actions_task ON video_task_actions(task_id,id DESC);

-- Account row locks serialize credential changes against new admissions.
CREATE OR REPLACE FUNCTION guard_video_account_change() RETURNS trigger AS $$
BEGIN
  IF TG_OP='DELETE' OR NEW.deleted_at IS DISTINCT FROM OLD.deleted_at
    OR NEW.proxy_id IS DISTINCT FROM OLD.proxy_id
    OR NEW.credentials IS DISTINCT FROM OLD.credentials THEN
    IF EXISTS(SELECT 1 FROM video_tasks WHERE account_id=OLD.id AND
       (status IN ('queued','processing') OR settlement IS NOT NULL OR
        (status='failed' AND upstream_video_url IS NOT NULL))) THEN
      RAISE EXCEPTION 'VIDEO_ACCOUNT_IN_USE: finish or reconcile pending video tasks before changing credentials, proxy, or deleting this account' USING ERRCODE='23514';
    END IF;
  END IF;
  IF TG_OP='DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS video_account_change_guard ON accounts;
CREATE TRIGGER video_account_change_guard BEFORE UPDATE OR DELETE ON accounts
  FOR EACH ROW EXECUTE FUNCTION guard_video_account_change();

CREATE OR REPLACE FUNCTION guard_video_storage_change() RETURNS trigger AS $$
DECLARE setting_name TEXT;
BEGIN
  IF TG_OP='DELETE' THEN setting_name=OLD.key; ELSE setting_name=NEW.key; END IF;
  IF setting_name IN ('image_storage_config','backup_s3_config') THEN
    IF TG_OP='UPDATE' AND NEW.value IS NOT DISTINCT FROM OLD.value THEN RETURN NEW; END IF;
    PERFORM pg_advisory_xact_lock(hashtextextended('video-storage-settings',0));
    IF EXISTS(SELECT 1 FROM video_tasks WHERE status IN ('queued','processing') OR
       settlement IS NOT NULL OR (status='failed' AND upstream_video_url IS NOT NULL) OR
       (storage_key IS NOT NULL AND storage_key<>'' AND storage_deleted_at IS NULL)) THEN
      RAISE EXCEPTION 'VIDEO_STORAGE_IN_USE: pending tasks or retained video objects still use this storage' USING ERRCODE='23514';
    END IF;
  END IF;
  IF TG_OP='DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS video_storage_change_guard ON settings;
CREATE TRIGGER video_storage_change_guard BEFORE INSERT OR UPDATE OR DELETE ON settings
  FOR EACH ROW EXECUTE FUNCTION guard_video_storage_change();
