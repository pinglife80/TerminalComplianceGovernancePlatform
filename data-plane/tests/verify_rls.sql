-- STD-DATA-001 / STD-DB-001：使用真实非 owner、非 BYPASSRLS 应用角色执行跨租户/区域反例。
\set ON_ERROR_STOP on

DO $$
BEGIN
    IF current_user <> 'tcgp_app' THEN
        RAISE EXCEPTION '必须使用 tcgp_app 执行，当前为 %', current_user;
    END IF;
    IF current_setting('is_superuser') = 'on' OR
       (SELECT rolbypassrls FROM pg_roles WHERE rolname = current_user) THEN
        RAISE EXCEPTION '应用角色仍绕过 RLS';
    END IF;
END $$;

BEGIN;
SELECT set_config('tcgp.tenant_id', '11111111-1111-4111-8111-111111111111', true);
SELECT set_config('tcgp.region_id', '22222222-2222-4222-8222-222222222222', true);
DELETE FROM ingest_dead_letter WHERE event_id = 'evt-rls-negative';
INSERT INTO ingest_dead_letter (
    tenant_id, region_id, event_id, source_id, source_type, protocol,
    reason, raw_sample, failed_at
) VALUES (
    '11111111-1111-4111-8111-111111111111', '22222222-2222-4222-8222-222222222222',
    'evt-rls-negative', 'synthetic', 'syslog', 'udp', 'rls test', decode('0102', 'hex'), now()
);
COMMIT;

BEGIN;
SELECT set_config('tcgp.tenant_id', '44444444-4444-4444-8444-444444444444', true);
SELECT set_config('tcgp.region_id', '22222222-2222-4222-8222-222222222222', true);
DO $$
DECLARE
    visible integer;
    changed integer;
BEGIN
    SELECT count(*) INTO visible FROM ingest_dead_letter WHERE event_id = 'evt-rls-negative';
    IF visible <> 0 THEN
        RAISE EXCEPTION '跨租户读取到 % 条死信', visible;
    END IF;
    UPDATE ingest_dead_letter SET reason = 'cross tenant write' WHERE event_id = 'evt-rls-negative';
    GET DIAGNOSTICS changed = ROW_COUNT;
    IF changed <> 0 THEN
        RAISE EXCEPTION '跨租户更新了 % 条死信', changed;
    END IF;
END $$;
COMMIT;

BEGIN;
SELECT set_config('tcgp.tenant_id', '11111111-1111-4111-8111-111111111111', true);
SELECT set_config('tcgp.region_id', '55555555-5555-4555-8555-555555555555', true);
DO $$
DECLARE
    visible integer;
BEGIN
    SELECT count(*) INTO visible FROM ingest_dead_letter WHERE event_id = 'evt-rls-negative';
    IF visible <> 0 THEN
        RAISE EXCEPTION '跨区域读取到 % 条死信', visible;
    END IF;
END $$;
COMMIT;

BEGIN;
SELECT set_config('tcgp.tenant_id', '11111111-1111-4111-8111-111111111111', true);
SELECT set_config('tcgp.region_id', '22222222-2222-4222-8222-222222222222', true);
DO $$
BEGIN
    BEGIN
        INSERT INTO ingest_dead_letter (
            tenant_id, region_id, event_id, source_id, source_type, protocol,
            reason, raw_sample, failed_at
        ) VALUES (
            '44444444-4444-4444-8444-444444444444', '22222222-2222-4222-8222-222222222222',
            'evt-rls-cross-insert', 'synthetic', 'syslog', 'udp', 'must fail', decode('00', 'hex'), now()
        );
        RAISE EXCEPTION '跨租户 WITH CHECK 写入未被拒绝';
    EXCEPTION WHEN insufficient_privilege THEN
        NULL;
    END;
END $$;
COMMIT;

RESET tcgp.tenant_id;
RESET tcgp.region_id;
DO $$
DECLARE
    visible integer;
BEGIN
    SELECT count(*) INTO visible FROM ingest_dead_letter;
    IF visible <> 0 THEN
        RAISE EXCEPTION '未设置作用域仍可读取 % 条死信', visible;
    END IF;
END $$;
