-- 仅供本地 Compose 与 CI 的隔离测试角色；生产由密钥系统注入独立凭证。
\set ON_ERROR_STOP on

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'tcgp_migrate') THEN
        CREATE ROLE tcgp_migrate LOGIN PASSWORD 'tcgp_migrate_dev_only';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'tcgp_app') THEN
        CREATE ROLE tcgp_app LOGIN PASSWORD 'tcgp_app_dev_only';
    END IF;
END $$;

ALTER ROLE tcgp_migrate NOSUPERUSER NOBYPASSRLS LOGIN PASSWORD 'tcgp_migrate_dev_only';
ALTER ROLE tcgp_app NOSUPERUSER NOBYPASSRLS LOGIN PASSWORD 'tcgp_app_dev_only';
GRANT USAGE, CREATE ON SCHEMA public TO tcgp_migrate;
GRANT USAGE ON SCHEMA public TO tcgp_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO tcgp_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO tcgp_app;
DO $$
BEGIN
    -- 集成测试以迁移角色创建隔离 schema，验证 FORCE RLS 对非超级用户生效。
    EXECUTE format('GRANT CREATE ON DATABASE %I TO tcgp_migrate', current_database());
END $$;
ALTER DEFAULT PRIVILEGES FOR ROLE tcgp_migrate IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO tcgp_app;
ALTER DEFAULT PRIVILEGES FOR ROLE tcgp_migrate IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO tcgp_app;
