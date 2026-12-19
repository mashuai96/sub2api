-- A NULL reservation means there is no proven upper bound. This includes
-- in-flight leases from older binaries. Age never authorizes a release.
ALTER TABLE personal_transfer_leases
    ADD COLUMN IF NOT EXISTS funding_state TEXT NOT NULL DEFAULT 'legacy'
        CHECK (funding_state IN ('legacy', 'active', 'bounded', 'review')),
    ADD COLUMN IF NOT EXISTS reserved_amount NUMERIC(20,8)
        CHECK (reserved_amount >= 0 AND reserved_amount < 'Infinity'::numeric);

-- Riyue releases can already contain these additive lease fields. Preserve the
-- existing constraints and data, but never accept a conflicting money guard.
DO $$
DECLARE
    expected RECORD;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint
                   WHERE conrelid = 'personal_transfer_leases'::regclass
                     AND conname = 'personal_transfer_bound') THEN
        ALTER TABLE personal_transfer_leases ADD CONSTRAINT personal_transfer_bound
            CHECK ((funding_state = 'bounded') = (reserved_amount IS NOT NULL));
    END IF;
    FOR expected IN SELECT * FROM (VALUES
        ('personal_transfer_bound', 'CHECK (((funding_state = ''bounded''::text) = (reserved_amount IS NOT NULL)))'),
        ('personal_transfer_leases_funding_state_check', 'CHECK ((funding_state = ANY (ARRAY[''legacy''::text, ''active''::text, ''bounded''::text, ''review''::text])))'),
        ('personal_transfer_leases_reserved_amount_check', 'CHECK (((reserved_amount >= (0)::numeric) AND (reserved_amount < ''Infinity''::numeric)))')
    ) AS guards(name, definition) LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_constraint
                       WHERE conrelid = 'personal_transfer_leases'::regclass
                         AND conname = expected.name AND contype = 'c' AND convalidated
                         AND pg_get_constraintdef(oid) = expected.definition) THEN
            RAISE EXCEPTION 'Incompatible personal transfer constraint: %', expected.name;
        END IF;
    END LOOP;
    IF NOT EXISTS (SELECT 1 FROM pg_attribute a JOIN pg_attrdef d
                   ON d.adrelid = a.attrelid AND d.adnum = a.attnum
                   WHERE a.attrelid = 'personal_transfer_leases'::regclass
                     AND a.attname = 'funding_state' AND a.attnotnull
                     AND format_type(a.atttypid, a.atttypmod) = 'text'
                     AND pg_get_expr(d.adbin, d.adrelid) = '''legacy''::text')
       OR NOT EXISTS (SELECT 1 FROM pg_attribute
                      WHERE attrelid = 'personal_transfer_leases'::regclass
                        AND attname = 'reserved_amount' AND NOT attnotnull
                        AND format_type(atttypid, atttypmod) = 'numeric(20,8)') THEN
        RAISE EXCEPTION 'Incompatible personal transfer reservation columns';
    END IF;
END $$;

-- Short-lived admission priority, only after an explicit, verified deposit.
-- No amount, credentials or instruction to execute a transfer lives here.
CREATE TABLE team_deposit_windows (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    token UUID NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);
