-- 区域检测结果。证据摘要只保留脱敏内容，禁止 L3 明文。

CREATE TABLE compliance_result (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    result_id varchar(128) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    device_id uuid,
    device_id_hash bytea NOT NULL,
    event_id varchar(128),
    rule_id varchar(128) NOT NULL,
    rule_version varchar(64) NOT NULL,
    verdict varchar(16) NOT NULL CHECK (verdict IN ('PASS', 'FAIL', 'UNKNOWN')),
    risk_level varchar(16) NOT NULL CHECK (risk_level IN ('LOW', 'MEDIUM', 'HIGH', 'CRITICAL')),
    matched_evidence jsonb NOT NULL DEFAULT '[]'::jsonb,
    evidence_schema_version integer NOT NULL DEFAULT 1 CHECK (evidence_schema_version > 0),
    evaluated_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by varchar(128) NOT NULL DEFAULT 'system',
    CONSTRAINT fk_compliance_result_device FOREIGN KEY (device_id) REFERENCES device (id),
    CONSTRAINT ck_compliance_result_device_hmac_len CHECK (octet_length(device_id_hash) = 32),
    CONSTRAINT ck_compliance_result_evidence_array CHECK (jsonb_typeof(matched_evidence) = 'array')
);

CREATE UNIQUE INDEX uk_compliance_result_result
    ON compliance_result (tenant_id, region_id, result_id);
CREATE INDEX idx_compliance_result_time
    ON compliance_result (tenant_id, region_id, evaluated_at DESC);
CREATE INDEX idx_compliance_result_device_time
    ON compliance_result (tenant_id, region_id, device_id_hash, evaluated_at DESC);
CREATE INDEX idx_compliance_result_verdict_time
    ON compliance_result (tenant_id, region_id, verdict, risk_level, evaluated_at DESC);

COMMENT ON TABLE compliance_result IS '区域检测结果；按租户+区域隔离，证据只存脱敏摘要';
COMMENT ON COLUMN compliance_result.device_id_hash IS '设备 HMAC-SHA256（32 字节），禁止明文 MAC/IP';
COMMENT ON COLUMN compliance_result.matched_evidence IS '脱敏证据摘要数组；禁止包含 L3 明文';
COMMENT ON COLUMN compliance_result.rule_version IS '产生结果的规则版本，用于审计与重放';
