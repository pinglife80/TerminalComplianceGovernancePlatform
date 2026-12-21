-- 区域审计哈希链。链键为 (tenant_id, chain_scope)，seq_no 在链内单调递增。

CREATE TABLE audit_record (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    chain_scope varchar(64) NOT NULL,
    seq_no bigint NOT NULL CHECK (seq_no > 0),
    actor varchar(128) NOT NULL,
    action varchar(64) NOT NULL,
    resource varchar(256) NOT NULL,
    before_state jsonb,
    after_state jsonb,
    result varchar(32) NOT NULL CHECK (result IN ('SUCCESS', 'FAILURE', 'DENIED')),
    trace_id varchar(64),
    prev_hash bytea NOT NULL,
    hash bytea NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ck_audit_record_prev_hash_len CHECK (octet_length(prev_hash) = 32),
    CONSTRAINT ck_audit_record_hash_len CHECK (octet_length(hash) = 32)
);

CREATE UNIQUE INDEX uk_audit_record_chain_seq
    ON audit_record (tenant_id, chain_scope, seq_no);
CREATE INDEX idx_audit_record_time
    ON audit_record (tenant_id, region_id, occurred_at DESC);
CREATE INDEX idx_audit_record_resource
    ON audit_record (tenant_id, region_id, resource, occurred_at DESC);

COMMENT ON TABLE audit_record IS '区域审计哈希链；链域取 region:<id>，中心只存摘要索引';
COMMENT ON COLUMN audit_record.chain_scope IS '链域，区域固定为 region:<region_id>';
COMMENT ON COLUMN audit_record.seq_no IS '链内单调序号，从 1 开始';
COMMENT ON COLUMN audit_record.before_state IS '变更前快照；敏感字段必须脱敏或省略';
COMMENT ON COLUMN audit_record.after_state IS '变更后快照；敏感字段必须脱敏或省略';
COMMENT ON COLUMN audit_record.prev_hash IS '前一条记录哈希（SHA-256，32 字节）';
COMMENT ON COLUMN audit_record.hash IS 'SHA256(prev_hash + canonical(record))，32 字节';
