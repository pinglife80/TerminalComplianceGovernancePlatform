-- 急停开关（系统设计 §5.11/§6.2/§8.2）：全局、区域、设备组级“停止自动处置”开关。
-- GLOBAL 使用全零 region_id 与空 device_group 作为唯一键哨兵；每次变更写审计并保留审批编号与第二复核人。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE emergency_stop (
    stop_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    scope varchar(16) NOT NULL CHECK (scope IN ('GLOBAL', 'REGION', 'DEVICE_GROUP')),
    region_id uuid NOT NULL,
    device_group varchar(64) NOT NULL DEFAULT '',
    enabled boolean NOT NULL,
    reason varchar(500) NOT NULL,
    approval_id varchar(128) NOT NULL,
    approved_by varchar(128) NOT NULL,
    actor varchar(128) NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    CONSTRAINT uq_emergency_stop_scope UNIQUE (tenant_id, scope, region_id, device_group),
    CONSTRAINT ck_emergency_stop_scope CHECK (
        (scope = 'GLOBAL'
            AND region_id = '00000000-0000-0000-0000-000000000000'::uuid
            AND device_group = '')
        OR (scope = 'REGION'
            AND region_id <> '00000000-0000-0000-0000-000000000000'::uuid
            AND device_group = '')
        OR (scope = 'DEVICE_GROUP'
            AND region_id <> '00000000-0000-0000-0000-000000000000'::uuid
            AND device_group ~ '^[A-Za-z0-9_-]{1,64}$')
    )
);

CREATE INDEX idx_emergency_stop_tenant_region
    ON emergency_stop (tenant_id, region_id, enabled);

COMMENT ON TABLE emergency_stop IS '急停开关：全局/区域/设备组级停止自动处置，按租户隔离并保留审批与双人复核信息';
COMMENT ON COLUMN emergency_stop.scope IS 'GLOBAL（租户全局）、REGION（当前区域）、DEVICE_GROUP（当前区域指定设备组）';
COMMENT ON COLUMN emergency_stop.approval_id IS '高风险操作审批编号（系统设计 §8.2）';
COMMENT ON COLUMN emergency_stop.approved_by IS '第二复核人，不得与操作人相同';
