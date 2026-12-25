-- 应急模式（系统设计 §11.4）：只读模式与单区域摘流。
-- 只读模式支持 GLOBAL（哨兵 region_id 全零）与 REGION；单区域摘流仅支持 REGION。
-- 每次变更写审计并保留审批编号与第二复核人。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE emergency_mode (
    mode_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    mode varchar(16) NOT NULL CHECK (mode IN ('READ_ONLY', 'REGION_SHED')),
    scope varchar(16) NOT NULL CHECK (scope IN ('GLOBAL', 'REGION')),
    region_id uuid NOT NULL,
    enabled boolean NOT NULL,
    reason varchar(500) NOT NULL,
    approval_id varchar(128) NOT NULL,
    approved_by varchar(128) NOT NULL,
    actor varchar(128) NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    CONSTRAINT uq_emergency_mode_scope UNIQUE (tenant_id, mode, scope, region_id),
    CONSTRAINT ck_emergency_mode_scope CHECK (
        (scope = 'GLOBAL'
            AND mode = 'READ_ONLY'
            AND region_id = '00000000-0000-0000-0000-000000000000'::uuid)
        OR (scope = 'REGION'
            AND region_id <> '00000000-0000-0000-0000-000000000000'::uuid)
    )
);

CREATE INDEX idx_emergency_mode_tenant_region
    ON emergency_mode (tenant_id, region_id, mode, enabled);

COMMENT ON TABLE emergency_mode IS '应急模式：只读模式（全局/区域）与单区域摘流（区域），按租户隔离并保留审批与双人复核信息';
COMMENT ON COLUMN emergency_mode.mode IS 'READ_ONLY（冻结管理写操作）、REGION_SHED（该区域摘流）';
COMMENT ON COLUMN emergency_mode.approval_id IS '高风险操作审批编号（系统设计 §8.2）';
COMMENT ON COLUMN emergency_mode.approved_by IS '第二复核人，不得与操作人相同';
