-- 身份字段来源可信度融合与跨设备冲突待确认队列（FR-IDN-02、系统设计 §5.3）：
-- device 增加各身份字段的融合基础分（source_weight × quality）与最近观测时间，
-- 新建 device_identity_conflict 保存跨设备身份冲突，供人工确认或忽略。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

ALTER TABLE device
    ADD COLUMN mac_score numeric(7, 6) NOT NULL DEFAULT 0 CHECK (mac_score >= 0 AND mac_score <= 1),
    ADD COLUMN ip_score numeric(7, 6) NOT NULL DEFAULT 0 CHECK (ip_score >= 0 AND ip_score <= 1),
    ADD COLUMN hostname_score numeric(7, 6) NOT NULL DEFAULT 0 CHECK (hostname_score >= 0 AND hostname_score <= 1),
    ADD COLUMN mac_observed_at timestamptz,
    ADD COLUMN ip_observed_at timestamptz,
    ADD COLUMN hostname_observed_at timestamptz;

CREATE TABLE device_identity_conflict (
    conflict_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    device_id uuid NOT NULL REFERENCES device (id),
    conflicting_device_id uuid NOT NULL REFERENCES device (id),
    field varchar(32) NOT NULL CHECK (field IN ('mac', 'ip', 'hostname')),
    value_cipher bytea NOT NULL,
    value_hmac bytea NOT NULL,
    source varchar(64) NOT NULL,
    weight numeric(5, 4) NOT NULL DEFAULT 0 CHECK (weight >= 0 AND weight <= 1),
    observed_at timestamptz NOT NULL,
    status varchar(24) NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'CONFIRMED', 'DISMISSED')),
    note varchar(512) NOT NULL DEFAULT '',
    resolved_by varchar(128),
    resolved_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by varchar(128) NOT NULL DEFAULT 'ingest-pipeline',
    CONSTRAINT ck_device_identity_conflict_distinct CHECK (device_id <> conflicting_device_id),
    CONSTRAINT ck_device_identity_conflict_hmac_len CHECK (octet_length(value_hmac) = 32),
    CONSTRAINT ck_device_identity_conflict_hmac_cipher CHECK (octet_length(value_cipher) > 0)
);

CREATE UNIQUE INDEX uk_device_identity_conflict_open
    ON device_identity_conflict (tenant_id, region_id, device_id, conflicting_device_id, field, value_hmac)
    WHERE status = 'OPEN';
CREATE INDEX idx_device_identity_conflict_status
    ON device_identity_conflict (tenant_id, region_id, status, observed_at DESC, created_at DESC);

ALTER TABLE device_identity_conflict ENABLE ROW LEVEL SECURITY;
ALTER TABLE device_identity_conflict FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_device_identity_conflict_tenant_region ON device_identity_conflict
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

COMMENT ON COLUMN device.mac_score IS 'MAC 融合基础分 source_weight × quality，生效分按 24h 半衰期衰减';
COMMENT ON COLUMN device.ip_score IS 'IP 融合基础分 source_weight × quality，生效分按 24h 半衰期衰减';
COMMENT ON COLUMN device.hostname_score IS '主机名融合基础分 source_weight × quality，生效分按 24h 半衰期衰减';
COMMENT ON TABLE device_identity_conflict IS '跨设备身份冲突待确认队列（仅密文与 HMAC，接口返回掩码值）';
