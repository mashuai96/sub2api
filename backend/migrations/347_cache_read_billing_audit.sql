ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS cache_read_billing JSONB;
COMMENT ON COLUMN usage_logs.cache_read_billing IS
    'Versioned cache-read billing policy, deterministic sample, original and billed token classification; NULL means no policy applied';
