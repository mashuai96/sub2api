-- Shared database, official Sub2API 2.30.2 + MS legacy video queue.
-- Keep the caller's UUID history view. Only the legacy account guard reads the legacy queue.
BEGIN;
SET LOCAL lock_timeout = '800ms';
SET LOCAL statement_timeout = '5s';
SET LOCAL search_path = pg_catalog, public, pg_temp;
DO $guard$
BEGIN
    IF NOT pg_try_advisory_xact_lock(694208311321144027) THEN
        RAISE EXCEPTION 'concurrent schema maintenance';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_proc p JOIN pg_trigger t ON t.tgfoid = p.oid
        WHERE p.oid = 'public.guard_video_account_change()'::regprocedure
          AND md5(p.prosrc) = 'e28cb67be9046d756df3504244ecf8cd'
          AND NOT p.prosecdef AND p.proconfig IS NULL
          AND t.tgrelid = 'public.accounts'::regclass AND t.tgenabled = 'O'
          AND t.tgname = 'video_account_change_guard'
    ) OR NOT EXISTS (
        SELECT 1 FROM pg_class WHERE oid = 'official9007.video_tasks'::regclass AND relkind = 'v'
    ) OR NOT EXISTS (
        SELECT 1 FROM pg_attribute WHERE attrelid = 'public.video_tasks'::regclass
          AND attname = 'settlement' AND atttypid = 'jsonb'::regtype AND NOT attisdropped
    ) THEN RAISE EXCEPTION 'unexpected legacy guard or video schema'; END IF;
END
$guard$;
ALTER FUNCTION public.guard_video_account_change() SET search_path TO pg_catalog, public, pg_temp;
SET LOCAL search_path = official9007, upstream9007, public;
DO $check$
BEGIN
    IF 'video_tasks'::regclass <> 'official9007.video_tasks'::regclass
       OR 'accounts'::regclass <> 'public.accounts'::regclass
       OR NOT EXISTS (SELECT FROM pg_proc WHERE oid = 'public.guard_video_account_change()'::regprocedure
           AND proconfig = ARRAY['search_path=pg_catalog, public, pg_temp']) THEN
        RAISE EXCEPTION 'guard binding check failed';
    END IF;
END
$check$;
CREATE TEMP TABLE acct_bind_check (id bigint,proxy_id bigint,deleted_at timestamptz,credentials jsonb) ON COMMIT DROP;
CREATE TRIGGER synthetic_legacy_guard BEFORE UPDATE OR DELETE ON acct_bind_check FOR EACH ROW EXECUTE FUNCTION public.guard_video_account_change();
INSERT INTO acct_bind_check VALUES (-91871431,NULL,NULL,'{}');
UPDATE acct_bind_check SET proxy_id = 1;
UPDATE acct_bind_check SET credentials = '{"test":true}'::jsonb;
DELETE FROM acct_bind_check;
DO $probe$
BEGIN
  IF EXISTS(SELECT 1 FROM acct_bind_check) OR 'video_tasks'::regclass <> 'official9007.video_tasks'::regclass THEN RAISE EXCEPTION 'unexpected trigger result'; END IF;
END $probe$;
COMMIT;
