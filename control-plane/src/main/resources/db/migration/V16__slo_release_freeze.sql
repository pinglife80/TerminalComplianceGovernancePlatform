-- M4-04 SLO、错误预算与发布冻结（FR-OBS-02、系统设计 §11.3/§12.4）：
-- 记录租户/区域维度的非紧急发布冻结状态（错误预算耗尽自动冻结或 ADMIN 手动冻结），
-- 按租户与区域启用 RLS；仅保存聚合指标与变更单号，不保存设备明细与 L3 明文。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE IF NOT EXISTS release_freeze_state (
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    frozen boolean NOT NULL,
    source varchar(32) NOT NULL CHECK (source IN ('SLO_ERROR_BUDGET', 'MANUAL')),
    trigger_slo varchar(64),
    reason varchar(500) NOT NULL,
    error_budget_remaining double precision,
    change_ticket varchar(128),
    updated_by varchar(128) NOT NULL,
    updated_at timestamptz NOT NULL,
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    PRIMARY KEY (tenant_id, region_id)
);

CREATE INDEX IF NOT EXISTS idx_release_freeze_updated_at
    ON release_freeze_state (updated_at DESC);

ALTER TABLE release_freeze_state ENABLE ROW LEVEL SECURITY;
ALTER TABLE release_freeze_state FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_region_isolation ON release_freeze_state
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid);

COMMENT ON TABLE release_freeze_state IS
    'M4-04 发布冻结状态：SLO 错误预算耗尽自动冻结或管理员手动冻结非紧急发布（按租户/区域 RLS 隔离）';
