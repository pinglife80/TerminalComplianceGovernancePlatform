-- M4-05 门户品牌/主题/文案配置（FR-POR-02/03、NFR-I18N-01、系统设计 §5.12）：
-- 按租户/区域保存品牌名称、标识、主题色、默认语言/时区与可配置文案覆盖；启用 RLS 隔离，
-- 仅保存展示配置，禁止写入 L3 明文、令牌或密钥。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE IF NOT EXISTS portal_config (
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    brand_name varchar(64) NOT NULL,
    logo_text varchar(16) NOT NULL,
    theme_primary_color varchar(7) NOT NULL CHECK (theme_primary_color ~ '^#[0-9a-fA-F]{6}$'),
    theme_header_bg varchar(7) NOT NULL CHECK (theme_header_bg ~ '^#[0-9a-fA-F]{6}$'),
    theme_sider_bg varchar(7) NOT NULL CHECK (theme_sider_bg ~ '^#[0-9a-fA-F]{6}$'),
    default_locale varchar(8) NOT NULL CHECK (default_locale IN ('zh-CN', 'en-US')),
    timezone varchar(64) NOT NULL,
    copy jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(copy) = 'object'),
    version integer NOT NULL CHECK (version > 0),
    updated_by varchar(128) NOT NULL,
    updated_at timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, region_id)
);

ALTER TABLE portal_config ENABLE ROW LEVEL SECURITY;
ALTER TABLE portal_config FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_region_isolation ON portal_config
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid);

COMMENT ON TABLE portal_config IS
    'M4-05 门户配置：品牌/主题/默认语言与时区/文案覆盖（按租户/区域 RLS 隔离，不含 L3 明文）';
