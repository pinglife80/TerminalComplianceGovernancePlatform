-- 被动指纹库运营与误识别复核（FR-IDN-03/FR-IDN-05、系统设计 §5.3）：
-- 保存 UA/TLS JA3/DHCP Option 55/SNMP 描述到设备类型的分类规则、低置信度复核与准确率统计。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE fingerprint_rule (
    fingerprint_id varchar(64) PRIMARY KEY,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    name varchar(128) NOT NULL,
    signal_type varchar(32) NOT NULL
        CHECK (signal_type IN ('UA', 'JA3', 'DHCP_OPTION55', 'SNMP_DESC')),
    match_type varchar(16) NOT NULL
        CHECK (match_type IN ('EXACT', 'PREFIX', 'CONTAINS')),
    pattern varchar(256) NOT NULL,
    device_type varchar(64) NOT NULL,
    vendor varchar(64) NOT NULL DEFAULT '',
    model varchar(64) NOT NULL DEFAULT '',
    os_type varchar(64) NOT NULL DEFAULT '',
    confidence numeric(5, 4) NOT NULL CHECK (confidence >= 0 AND confidence <= 1),
    priority integer NOT NULL DEFAULT 50 CHECK (priority >= 0 AND priority <= 1000),
    enabled boolean NOT NULL DEFAULT true,
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    created_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_by varchar(128) NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ck_fingerprint_rule_pattern CHECK (length(btrim(pattern)) > 0)
);

CREATE UNIQUE INDEX uk_fingerprint_rule_pattern
    ON fingerprint_rule (tenant_id, region_id, signal_type, match_type, lower(pattern));
CREATE INDEX idx_fingerprint_rule_device_type
    ON fingerprint_rule (tenant_id, region_id, device_type, priority DESC);

ALTER TABLE fingerprint_rule ENABLE ROW LEVEL SECURITY;
ALTER TABLE fingerprint_rule FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_fingerprint_rule_tenant_region ON fingerprint_rule
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

CREATE TABLE fingerprint_review (
    review_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    device_id uuid REFERENCES device (id),
    device_id_hash bytea NOT NULL,
    event_id varchar(128) NOT NULL DEFAULT '',
    fingerprint_id varchar(64) NOT NULL DEFAULT '',
    observed_type varchar(64) NOT NULL,
    observed_confidence numeric(5, 4) NOT NULL CHECK (observed_confidence >= 0 AND observed_confidence <= 1),
    signal_type varchar(32) NOT NULL DEFAULT '',
    signal_value varchar(512) NOT NULL DEFAULT '',
    status varchar(16) NOT NULL DEFAULT 'OPEN'
        CHECK (status IN ('OPEN', 'CONFIRMED', 'CORRECTED', 'DISMISSED')),
    reviewed_type varchar(64),
    reviewed_by varchar(128),
    review_note varchar(512),
    reviewed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ck_fingerprint_review_hash CHECK (octet_length(device_id_hash) = 32),
    CONSTRAINT ck_fingerprint_review_resolution CHECK (
        (status = 'OPEN' AND reviewed_at IS NULL AND reviewed_by IS NULL)
        OR (status <> 'OPEN' AND reviewed_at IS NOT NULL AND reviewed_by IS NOT NULL)
    )
);

CREATE UNIQUE INDEX uk_fingerprint_review_open
    ON fingerprint_review (tenant_id, region_id, device_id_hash, signal_type, observed_type)
    WHERE status = 'OPEN';
CREATE INDEX idx_fingerprint_review_status
    ON fingerprint_review (tenant_id, region_id, status, created_at DESC);
CREATE INDEX idx_fingerprint_review_device
    ON fingerprint_review (tenant_id, region_id, device_id);

ALTER TABLE fingerprint_review ENABLE ROW LEVEL SECURITY;
ALTER TABLE fingerprint_review FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_fingerprint_review_tenant_region ON fingerprint_review
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

COMMENT ON TABLE fingerprint_rule IS '被动指纹分类规则（UA/JA3/DHCP Option 55/SNMP 描述 → 设备类型与置信度，FR-IDN-03/05）';
COMMENT ON TABLE fingerprint_review IS '低置信度指纹分类人工复核与准确率统计来源（FR-IDN-05）';
COMMENT ON COLUMN fingerprint_review.signal_value IS '触发复核的指纹信号取值（脱敏后截断，不含 L3 主机名/IP/MAC/账号）';
