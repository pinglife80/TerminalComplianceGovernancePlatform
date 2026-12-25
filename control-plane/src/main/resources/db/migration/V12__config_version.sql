-- 配置版本管理（FR-GOV-05、系统设计 §5.11/§6.2）：配置类型/范围/版本单调递增、规范化校验和、
-- 内容引用、下发模式与发布状态；版本发布记录可追溯（created_by/published_by/时间）。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE config_version (
    id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    type varchar(64) NOT NULL,
    scope varchar(128) NOT NULL,
    version integer NOT NULL CHECK (version > 0),
    checksum varchar(64) NOT NULL,
    content_ref varchar(256) NOT NULL,
    content jsonb NOT NULL,
    rollout_mode varchar(16) NOT NULL DEFAULT 'FULL' CHECK (
        rollout_mode IN ('FULL', 'INCREMENTAL', 'CANARY', 'SCHEDULED')
    ),
    canary_percent integer CHECK (canary_percent IS NULL OR canary_percent BETWEEN 1 AND 100),
    effective_from timestamptz,
    effective_until timestamptz,
    status varchar(16) NOT NULL DEFAULT 'DRAFT' CHECK (
        status IN ('DRAFT', 'PUBLISHED', 'ARCHIVED')
    ),
    created_by varchar(128) NOT NULL,
    published_by varchar(128),
    published_at timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT uq_config_version UNIQUE (tenant_id, type, scope, version),
    CONSTRAINT ck_config_type CHECK (type ~ '^[A-Za-z][A-Za-z0-9_.-]{0,63}$'),
    CONSTRAINT ck_config_scope CHECK (scope ~ '^[A-Za-z][A-Za-z0-9_.:-]{0,127}$'),
    CONSTRAINT ck_config_checksum CHECK (checksum ~ '^[0-9a-f]{64}$'),
    CONSTRAINT ck_config_canary CHECK (
        (rollout_mode = 'CANARY' AND canary_percent IS NOT NULL)
        OR (rollout_mode <> 'CANARY' AND canary_percent IS NULL)
    ),
    CONSTRAINT ck_config_window CHECK (
        effective_from IS NULL OR effective_until IS NULL OR effective_until > effective_from
    )
);

CREATE INDEX idx_config_version_region ON config_version (
    tenant_id, region_id, type, scope, version DESC
);
CREATE INDEX idx_config_version_published ON config_version (tenant_id, region_id, status)
    WHERE status = 'PUBLISHED';

COMMENT ON TABLE config_version IS '版本化配置：类型+范围+版本唯一、校验和、内容引用与发布轨迹';
COMMENT ON COLUMN config_version.content_ref IS '配置内容引用（content 对应版本化寻址 URI）';
COMMENT ON COLUMN config_version.status IS 'DRAFT 草稿 / PUBLISHED 已发布 / ARCHIVED 已归档';
