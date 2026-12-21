SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE IF NOT EXISTS rule_version (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    rule_id varchar(128) NOT NULL,
    version integer NOT NULL CHECK (version > 0),
    dsl_json jsonb NOT NULL,
    checksum varchar(64) NOT NULL CHECK (checksum ~ '^[0-9a-f]{64}$'),
    created_by varchar(256) NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT uk_rule_version_tenant_rule_version UNIQUE (tenant_id, rule_id, version)
);

CREATE TABLE IF NOT EXISTS rule_release (
    id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    rule_id varchar(128) NOT NULL,
    rule_version_id uuid NOT NULL REFERENCES rule_version(id),
    desired_version bigint NOT NULL CHECK (desired_version > 0),
    checksum varchar(64) NOT NULL,
    content_fingerprint varchar(64) NOT NULL,
    status varchar(32) NOT NULL CHECK (status IN
        ('VALIDATED', 'DISTRIBUTING', 'ACKED', 'ACTIVE', 'FAILED', 'ROLLED_BACK')),
    requires_approval boolean NOT NULL,
    approved_by varchar(256),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT uk_rule_release_region_desired UNIQUE (tenant_id, region_id, desired_version)
);

CREATE INDEX IF NOT EXISTS idx_rule_release_scope_rule
    ON rule_release (tenant_id, region_id, rule_id, desired_version DESC);
CREATE INDEX IF NOT EXISTS idx_rule_release_scope_updated
    ON rule_release (tenant_id, region_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS rule_region_sequence (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    desired_version bigint NOT NULL CHECK (desired_version >= 0),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT uk_rule_region_sequence_scope UNIQUE (tenant_id, region_id)
);

CREATE TABLE IF NOT EXISTS rule_region_state (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    rule_id varchar(128) NOT NULL,
    desired_release_id uuid REFERENCES rule_release(id),
    desired_version bigint,
    desired_rule_version integer,
    desired_checksum varchar(64),
    actual_version integer,
    actual_checksum varchar(64),
    actual_desired_version bigint,
    outcome varchar(64),
    reported_at timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT uk_rule_region_state_scope_rule UNIQUE (tenant_id, region_id, rule_id)
);

CREATE INDEX IF NOT EXISTS idx_rule_region_state_desired
    ON rule_region_state (tenant_id, region_id, desired_release_id);

CREATE TABLE IF NOT EXISTS rule_write_idempotency (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    operation varchar(32) NOT NULL CHECK (operation IN ('PUBLISH', 'APPROVE', 'ACK', 'ROLLBACK')),
    idempotency_key varchar(200) NOT NULL,
    request_hash varchar(64) NOT NULL CHECK (request_hash ~ '^[0-9a-f]{64}$'),
    response_json jsonb NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    CONSTRAINT uk_rule_write_idempotency_scope_key
        UNIQUE (tenant_id, region_id, operation, idempotency_key),
    CONSTRAINT ck_rule_write_idempotency_expiry CHECK (expires_at > created_at)
);

CREATE INDEX IF NOT EXISTS idx_rule_write_idempotency_expiry
    ON rule_write_idempotency (expires_at);

CREATE OR REPLACE FUNCTION reject_rule_version_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'rule_version is immutable';
END;
$$;

DROP TRIGGER IF EXISTS trg_rule_version_immutable ON rule_version;
CREATE TRIGGER trg_rule_version_immutable
BEFORE UPDATE OR DELETE ON rule_version
FOR EACH ROW EXECUTE FUNCTION reject_rule_version_mutation();

ALTER TABLE rule_version ENABLE ROW LEVEL SECURITY;
ALTER TABLE rule_version FORCE ROW LEVEL SECURITY;
ALTER TABLE rule_release ENABLE ROW LEVEL SECURITY;
ALTER TABLE rule_release FORCE ROW LEVEL SECURITY;
ALTER TABLE rule_region_sequence ENABLE ROW LEVEL SECURITY;
ALTER TABLE rule_region_sequence FORCE ROW LEVEL SECURITY;
ALTER TABLE rule_region_state ENABLE ROW LEVEL SECURITY;
ALTER TABLE rule_region_state FORCE ROW LEVEL SECURITY;
ALTER TABLE rule_write_idempotency ENABLE ROW LEVEL SECURITY;
ALTER TABLE rule_write_idempotency FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON rule_version
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY tenant_region_isolation ON rule_release
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid);

CREATE POLICY tenant_region_isolation ON rule_region_sequence
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid);

CREATE POLICY tenant_region_isolation ON rule_region_state
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid);

CREATE POLICY tenant_region_isolation ON rule_write_idempotency
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid);

COMMENT ON TABLE rule_version IS 'STD-RULE-001：不可变规则 DSL 版本与规范化 SHA-256';
COMMENT ON COLUMN rule_version.dsl_json IS '已发布 DSL 快照；由触发器禁止更新和删除';
COMMENT ON COLUMN rule_version.checksum IS '规范化 DSL 的 SHA-256，供区域 ACK 对账';
COMMENT ON TABLE rule_release IS 'STD-RULE-001：按租户、区域和规则隔离的发布历史';
COMMENT ON COLUMN rule_release.desired_version IS '租户区域内单调递增的期望状态版本';
COMMENT ON TABLE rule_region_state IS '区域期望与实际版本、checksum 和上报结果';
COMMENT ON TABLE rule_region_sequence IS '数据库兜底的区域期望版本序列';
COMMENT ON TABLE rule_write_idempotency IS 'STD-API-001 §5.6：写键、请求摘要、首次结果及 24 小时有效期';
COMMENT ON COLUMN rule_write_idempotency.request_hash IS '完整写请求的 SHA-256，同键不同请求必须冲突';
COMMENT ON COLUMN rule_write_idempotency.response_json IS '首次成功写操作结果，重放不得重新执行业务';
