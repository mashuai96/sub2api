-- Only for the exact account guard patched by this release. Reinstates the old name resolution.
BEGIN;
SET LOCAL lock_timeout = '800ms';
SET LOCAL statement_timeout = '5s';
DO $guard$
BEGIN
    IF NOT pg_try_advisory_xact_lock(694208311321144027) OR NOT EXISTS (
        SELECT FROM pg_catalog.pg_proc WHERE oid = 'public.guard_video_account_change()'::regprocedure
        AND md5(prosrc) = 'e28cb67be9046d756df3504244ecf8cd'
        AND proconfig = ARRAY['search_path=pg_catalog, public, pg_temp']
    ) THEN RAISE EXCEPTION 'guard has changed or another migration is active'; END IF;
END
$guard$;
ALTER FUNCTION public.guard_video_account_change() RESET search_path;
COMMIT;
