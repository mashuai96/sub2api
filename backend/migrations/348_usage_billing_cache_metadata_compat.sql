-- Mixed-version recovery may deserialize a newer durable event with an older
-- UsageLog struct. Recover additive metadata from the immutable event at INSERT,
-- without changing tokens, money, historical rows, or the financial command.
CREATE OR REPLACE FUNCTION preserve_usage_billing_cache_metadata()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    frozen JSONB;
    audit JSONB;
    ttl_30m INTEGER;
    ttl_12h INTEGER;
BEGIN
    SELECT payload->'usage' INTO frozen FROM usage_billing_events
    WHERE request_id=NEW.request_id AND api_key_id=NEW.api_key_id
      AND schema_version=1;
    IF frozen IS NULL OR frozen->>'UserID' IS DISTINCT FROM NEW.user_id::text
       OR frozen->>'AccountID' IS DISTINCT FROM NEW.account_id::text THEN
        RETURN NEW;
    END IF;

    audit := NULLIF(frozen->'CacheReadBilling', 'null'::jsonb);
    ttl_30m := COALESCE((frozen->>'CacheCreation30mTokens')::INTEGER, 0);
    ttl_12h := COALESCE((frozen->>'CacheCreation12hTokens')::INTEGER, 0);
    IF audit IS NOT NULL THEN
        IF jsonb_typeof(audit)<>'object'
           OR frozen->>'InputTokens' IS DISTINCT FROM NEW.input_tokens::text
           OR frozen->>'CacheReadTokens' IS DISTINCT FROM NEW.cache_read_tokens::text
           OR (NEW.cache_read_billing IS NOT NULL AND NEW.cache_read_billing<>audit) THEN
            RAISE EXCEPTION 'immutable cache billing metadata mismatch';
        END IF;
        NEW.cache_read_billing := audit;
    END IF;
    IF ttl_30m<0 OR ttl_12h<0
       OR (ttl_30m>0 AND NEW.cache_creation_30m_tokens NOT IN (0,ttl_30m))
       OR (ttl_12h>0 AND NEW.cache_creation_12h_tokens NOT IN (0,ttl_12h)) THEN
        RAISE EXCEPTION 'immutable cache TTL metadata mismatch';
    END IF;
    IF ttl_30m>0 THEN NEW.cache_creation_30m_tokens := ttl_30m; END IF;
    IF ttl_12h>0 THEN NEW.cache_creation_12h_tokens := ttl_12h; END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS usage_billing_cache_metadata_compat ON usage_logs;
CREATE TRIGGER usage_billing_cache_metadata_compat BEFORE INSERT ON usage_logs
FOR EACH ROW EXECUTE FUNCTION preserve_usage_billing_cache_metadata();
