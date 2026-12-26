-- FR-GOV-01 设备组（deviceGroup）数据域隔离：设备、检测结果、处置指令与告警均记录归属设备组。
-- 默认 'default' 保持既有历史数据与无设备组限制主体的兼容行为。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

ALTER TABLE device
    ADD COLUMN IF NOT EXISTS device_group varchar(64) NOT NULL DEFAULT 'default';

ALTER TABLE compliance_result
    ADD COLUMN IF NOT EXISTS device_group varchar(64) NOT NULL DEFAULT 'default';

ALTER TABLE action
    ADD COLUMN IF NOT EXISTS device_group varchar(64) NOT NULL DEFAULT 'default';

ALTER TABLE alert
    ADD COLUMN IF NOT EXISTS device_group varchar(64) NOT NULL DEFAULT 'default';

CREATE INDEX IF NOT EXISTS idx_device_group
    ON device (tenant_id, region_id, device_group, last_seen DESC)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_compliance_result_group_time
    ON compliance_result (tenant_id, region_id, device_group, evaluated_at DESC);

CREATE INDEX IF NOT EXISTS idx_action_group_time
    ON action (tenant_id, region_id, device_group, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_alert_group_time
    ON alert (tenant_id, region_id, device_group, created_at DESC);

COMMENT ON COLUMN device.device_group IS '设备组数据域标识，默认 default；用于 FR-GOV-01 三级数据域隔离';
COMMENT ON COLUMN compliance_result.device_group IS '检测结果产生时设备所属设备组，用于查询下推与越权校验';
COMMENT ON COLUMN action.device_group IS '处置动作设备组归属，用于查询过滤与跨设备组拒绝';
COMMENT ON COLUMN alert.device_group IS '告警设备组归属，用于查询过滤与跨设备组拒绝';
