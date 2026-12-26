-- G-13 门户配置通知模板/术语表与草稿-预览-发布-回滚版本流（FR-POR-02、系统设计 §5.12）：
-- portal_config 增加通知模板与术语表 JSON；portal_config_version 追加不可变配置快照与状态
-- （DRAFT/PUBLISHED/SUPERSEDED），按租户/区域 RLS 隔离，禁止写入 L3 明文、令牌或密钥。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

ALTER TABLE portal_config
    ADD COLUMN IF NOT EXISTS notification_templates jsonb NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE portal_config
    ADD COLUMN IF NOT EXISTS glossary jsonb NOT NULL DEFAULT '{}'::jsonb;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'ck_portal_config_notification_templates'
    ) THEN
        ALTER TABLE portal_config
            ADD CONSTRAINT ck_portal_config_notification_templates
            CHECK (jsonb_typeof(notification_templates) = 'object');
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'ck_portal_config_glossary'
    ) THEN
        ALTER TABLE portal_config
            ADD CONSTRAINT ck_portal_config_glossary
            CHECK (jsonb_typeof(glossary) = 'object');
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS portal_config_version (
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    version integer NOT NULL CHECK (version > 0),
    status varchar(16) NOT NULL CHECK (status IN ('DRAFT', 'PUBLISHED', 'SUPERSEDED')),
    config jsonb NOT NULL CHECK (jsonb_typeof(config) = 'object'),
    source_version integer,
    created_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL,
    published_by varchar(128),
    published_at timestamptz,
    PRIMARY KEY (tenant_id, region_id, version)
);

CREATE INDEX IF NOT EXISTS idx_portal_config_version_scope
    ON portal_config_version (tenant_id, region_id, version DESC);

ALTER TABLE portal_config_version ENABLE ROW LEVEL SECURITY;
ALTER TABLE portal_config_version FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_region_isolation ON portal_config_version
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid);

COMMENT ON TABLE portal_config_version IS
    'G-13 门户配置版本流：草稿/发布/回滚快照（按租户/区域 RLS 隔离，不含 L3 明文）';
COMMENT ON COLUMN portal_config.notification_templates IS
    '门户通知模板覆盖（允许键 alert.subject/alert.body/action.subject/action.body/report.subject/report.body/digest.subject/digest.body）';
COMMENT ON COLUMN portal_config.glossary IS
    '门户术语表覆盖（允许键 device/region/tenant/alert/enforcement/compliance_result/false_positive/policy/rule/config_version/model）';
