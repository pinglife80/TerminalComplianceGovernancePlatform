-- 租户与区域治理（FR-GOV-01、系统设计 §5.11/§6.2）：租户层级、区域时区/数据留存/跨境策略与启停状态。
-- 区域归属租户（删除租户受 RESTRICT 级联检查保护），控制面仓储按当前租户/区域范围读写。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE tenant (
    tenant_id uuid PRIMARY KEY,
    name varchar(128) NOT NULL,
    status varchar(16) NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'SUSPENDED')),
    created_by varchar(128) NOT NULL,
    updated_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    revision integer NOT NULL DEFAULT 1 CHECK (revision > 0),
    CONSTRAINT ck_tenant_name CHECK (char_length(btrim(name)) BETWEEN 1 AND 128)
);

CREATE TABLE region (
    tenant_id uuid NOT NULL REFERENCES tenant (tenant_id) ON DELETE RESTRICT,
    region_id uuid NOT NULL,
    name varchar(128) NOT NULL,
    timezone varchar(64) NOT NULL,
    data_retention_days integer NOT NULL DEFAULT 365 CHECK (data_retention_days BETWEEN 1 AND 3650),
    cross_border_policy varchar(16) NOT NULL DEFAULT 'DENY' CHECK (
        cross_border_policy IN ('ALLOW', 'DENY', 'REVIEW')
    ),
    status varchar(16) NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'SUSPENDED')),
    created_by varchar(128) NOT NULL,
    updated_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    revision integer NOT NULL DEFAULT 1 CHECK (revision > 0),
    PRIMARY KEY (tenant_id, region_id),
    CONSTRAINT ck_region_name CHECK (char_length(btrim(name)) BETWEEN 1 AND 128),
    CONSTRAINT ck_region_timezone CHECK (char_length(btrim(timezone)) BETWEEN 1 AND 64)
);

CREATE INDEX idx_region_tenant ON region (tenant_id, name, region_id);

COMMENT ON TABLE tenant IS '租户治理元数据：名称、启停状态与修订号';
COMMENT ON TABLE region IS '区域治理元数据：时区、数据留存天数、跨境策略与启停状态';
COMMENT ON COLUMN region.cross_border_policy IS '跨境策略：ALLOW 允许 / DENY 禁止 / REVIEW 需复核';
