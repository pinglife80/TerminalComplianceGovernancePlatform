-- 区域 schema 结构校验，供 CI 在 Flyway migrate 后执行。
\set ON_ERROR_STOP on

DO $$
DECLARE
    missing text;
BEGIN
    SELECT string_agg(t, ', ') INTO missing
    FROM unnest(ARRAY[
        'device', 'device_identity_history', 'event_record', 'compliance_result',
        'action', 'action_attempt', 'action_dead_letter', 'action_alert', 'action_approval',
        'alert', 'alert_event', 'alert_notification',
        'ingest_dead_letter', 'audit_record', 'outbox'
    ]) AS t
    WHERE NOT EXISTS (
        SELECT 1 FROM information_schema.tables
        WHERE table_schema = 'public' AND table_name = t
    );
    IF missing IS NOT NULL THEN
        RAISE EXCEPTION '缺少表: %', missing;
    END IF;
END $$;

DO $$
DECLARE
    missing text;
BEGIN
    SELECT string_agg(c, ', ') INTO missing
    FROM unnest(ARRAY[
        'mac_cipher', 'mac_hmac', 'ip_cipher', 'ip_hmac', 'hostname_cipher', 'hostname_hmac'
    ]) AS c
    WHERE NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'device' AND column_name = c
    );
    IF missing IS NOT NULL THEN
        RAISE EXCEPTION 'device 缺少 L3 密文/HMAC 列: %', missing;
    END IF;
END $$;

DO $$
DECLARE
    missing text;
BEGIN
    SELECT string_agg(cols.t || '.' || cols.c, ', ') INTO missing
    FROM (VALUES
        ('device', 'mac_hmac_previous'),
        ('device', 'ip_hmac_previous'),
        ('device', 'hostname_hmac_previous'),
        ('device_identity_history', 'value_hmac_previous'),
        ('event_record', 'device_id_hash_previous'),
        ('compliance_result', 'device_id_hash_previous'),
        ('action', 'device_id_hash_previous')
    ) AS cols(t, c)
    WHERE NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = cols.t AND column_name = cols.c
    );
    IF missing IS NOT NULL THEN
        RAISE EXCEPTION '缺少 HMAC 盐轮换过渡列: %', missing;
    END IF;
END $$;

DO $$
DECLARE
    missing text;
BEGIN
    SELECT string_agg(t, ', ') INTO missing
    FROM unnest(ARRAY[
        'device', 'device_identity_history', 'event_record', 'compliance_result',
        'action', 'action_attempt', 'action_dead_letter', 'action_alert', 'action_approval',
        'alert', 'alert_event', 'alert_notification',
        'ingest_dead_letter', 'audit_record', 'outbox'
    ]) AS t
    WHERE NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = t AND column_name = 'tenant_id'
    ) OR NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = t AND column_name = 'region_id'
    );
    IF missing IS NOT NULL THEN
        RAISE EXCEPTION '缺少租户/区域隔离列: %', missing;
    END IF;
END $$;

DO $$
DECLARE
    missing text;
BEGIN
    SELECT string_agg(tablename, ', ') INTO missing
    FROM pg_tables
    WHERE schemaname = 'public'
      AND tablename IN (
          'device', 'device_identity_history', 'event_record', 'compliance_result',
          'action', 'action_attempt', 'action_dead_letter', 'action_alert', 'action_approval',
        'alert', 'alert_event', 'alert_notification',
          'ingest_dead_letter', 'audit_record', 'outbox'
      )
      AND NOT rowsecurity;
    IF missing IS NOT NULL THEN
        RAISE EXCEPTION '未启用 RLS 的表: %', missing;
    END IF;
END $$;

DO $$
DECLARE
    missing text;
BEGIN
    SELECT string_agg(relname, ', ') INTO missing
    FROM pg_class
    WHERE relnamespace = 'public'::regnamespace
      AND relname IN (
          'device', 'device_identity_history', 'event_record', 'compliance_result',
          'action', 'action_attempt', 'action_dead_letter', 'action_alert', 'action_approval',
        'alert', 'alert_event', 'alert_notification',
          'ingest_dead_letter', 'audit_record', 'outbox'
      )
      AND NOT relforcerowsecurity;
    IF missing IS NOT NULL THEN
        RAISE EXCEPTION '未启用 FORCE RLS 的表: %', missing;
    END IF;
END $$;

DO $$
BEGIN
    IF (SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = 'tcgp_app') THEN
        RAISE EXCEPTION 'tcgp_app 不得为 superuser 或 BYPASSRLS';
    END IF;
    IF (SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = 'tcgp_migrate') THEN
        RAISE EXCEPTION 'tcgp_migrate 不得为 superuser 或 BYPASSRLS';
    END IF;
    IF EXISTS (
        SELECT 1 FROM pg_tables
        WHERE schemaname = 'public' AND tableowner = 'tcgp_app'
    ) THEN
        RAISE EXCEPTION 'tcgp_app 不得拥有任何业务表';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_tables
        WHERE schemaname = 'public' AND tablename = 'action' AND tableowner = 'tcgp_migrate'
    ) THEN
        RAISE EXCEPTION 'action 必须由独立迁移 owner 所有';
    END IF;
END $$;
