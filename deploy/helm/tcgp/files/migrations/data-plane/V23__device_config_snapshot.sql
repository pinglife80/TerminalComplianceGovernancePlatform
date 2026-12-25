-- 设备配置快照、差异比对与一键恢复（FR-ENF-07、系统设计 §5.7）：
-- 保存下发前/人工/恢复前的受限 ACL 状态快照（不含明文凭据），支持按快照比对与恢复。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE device_config_snapshot (
    snapshot_id varchar(64) PRIMARY KEY,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    device_id_hash bytea NOT NULL,
    label varchar(128) NOT NULL DEFAULT '',
    reason varchar(512) NOT NULL DEFAULT '',
    source varchar(16) NOT NULL CHECK (source IN ('MANUAL', 'PRE_COMMAND', 'PRE_RESTORE')),
    command_id varchar(128),
    entries jsonb NOT NULL DEFAULT '[]'::jsonb,
    entry_count integer NOT NULL DEFAULT 0 CHECK (entry_count >= 0),
    checksum varchar(64) NOT NULL,
    captured_by varchar(128) NOT NULL DEFAULT 'system',
    captured_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ck_device_config_snapshot_hash CHECK (octet_length(device_id_hash) = 32),
    CONSTRAINT ck_device_config_snapshot_entries CHECK (jsonb_typeof(entries) = 'array')
);

CREATE INDEX idx_device_config_snapshot_device
    ON device_config_snapshot (tenant_id, region_id, device_id_hash, captured_at DESC);

ALTER TABLE device_config_snapshot ENABLE ROW LEVEL SECURITY;
ALTER TABLE device_config_snapshot FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_device_config_snapshot_tenant_region ON device_config_snapshot
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

COMMENT ON TABLE device_config_snapshot IS '设备配置快照（受限 ACL 状态，用于差异比对与一键恢复，FR-ENF-07）';
COMMENT ON COLUMN device_config_snapshot.source IS 'MANUAL 人工抓取、PRE_COMMAND 处置下发前自动快照、PRE_RESTORE 恢复前自动快照';
COMMENT ON COLUMN device_config_snapshot.entries IS '规范化后的 ACL 状态条目数组（action/value）';
COMMENT ON COLUMN device_config_snapshot.checksum IS '规范化条目内容的 SHA-256 十六进制摘要';
