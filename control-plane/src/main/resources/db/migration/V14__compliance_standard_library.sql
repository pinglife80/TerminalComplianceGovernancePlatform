-- M4-03 合规标准库（FR-GOV-06、FR-DET-02、系统设计 §5.11）：
-- 标准/条款/规则模板映射（L1 公开目录）与租户区域裁剪 Profile 版本化；
-- 模板发布复用规则校验/审批/灰度/回滚流程，Profile 版本追加不可变并保留裁剪与规则追溯。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE IF NOT EXISTS compliance_standard (
    code varchar(64) PRIMARY KEY,
    name varchar(200) NOT NULL,
    version varchar(64) NOT NULL,
    publisher varchar(200) NOT NULL,
    description varchar(1000) NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    CONSTRAINT ck_compliance_standard_code CHECK (code ~ '^[A-Za-z0-9][A-Za-z0-9._-]{1,63}$')
);

CREATE TABLE IF NOT EXISTS compliance_clause (
    standard_code varchar(64) NOT NULL
        REFERENCES compliance_standard(code) ON DELETE RESTRICT,
    clause_id varchar(64) NOT NULL,
    title varchar(200) NOT NULL,
    control_domain varchar(100) NOT NULL,
    requirement varchar(2000) NOT NULL,
    baseline_level varchar(32) NOT NULL DEFAULT 'BASELINE',
    sort_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (standard_code, clause_id)
);

CREATE TABLE IF NOT EXISTS compliance_rule_template (
    id uuid PRIMARY KEY,
    standard_code varchar(64) NOT NULL,
    clause_id varchar(64) NOT NULL,
    template_key varchar(64) NOT NULL,
    version integer NOT NULL CHECK (version > 0),
    name varchar(200) NOT NULL,
    description varchar(1000) NOT NULL DEFAULT '',
    rule_dsl jsonb NOT NULL,
    parameter_schema jsonb NOT NULL DEFAULT '{}'::jsonb,
    default_params jsonb NOT NULL DEFAULT '{}'::jsonb,
    risk_level varchar(16) NOT NULL CHECK (risk_level IN ('LOW', 'MEDIUM', 'HIGH', 'CRITICAL')),
    action_type varchar(32) NOT NULL,
    created_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT fk_compliance_template_clause FOREIGN KEY (standard_code, clause_id)
        REFERENCES compliance_clause(standard_code, clause_id) ON DELETE RESTRICT,
    CONSTRAINT uk_compliance_template_version UNIQUE (standard_code, template_key, version),
    CONSTRAINT ck_compliance_template_key CHECK (template_key ~ '^[a-z][a-z0-9-]{1,63}$'),
    CONSTRAINT ck_compliance_template_dsl CHECK (jsonb_typeof(rule_dsl) = 'object'),
    CONSTRAINT ck_compliance_template_params CHECK (
        jsonb_typeof(parameter_schema) = 'object' AND jsonb_typeof(default_params) = 'object'
    )
);

CREATE INDEX IF NOT EXISTS idx_compliance_template_clause
    ON compliance_rule_template (standard_code, clause_id, template_key, version DESC);

CREATE TABLE IF NOT EXISTS compliance_profile (
    id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    standard_code varchar(64) NOT NULL
        REFERENCES compliance_standard(code) ON DELETE RESTRICT,
    name varchar(200) NOT NULL,
    description varchar(1000) NOT NULL DEFAULT '',
    latest_version integer NOT NULL CHECK (latest_version > 0),
    created_by varchar(200) NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT uk_compliance_profile_scope_name
        UNIQUE (tenant_id, region_id, standard_code, name)
);

CREATE INDEX IF NOT EXISTS idx_compliance_profile_scope
    ON compliance_profile (tenant_id, region_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS compliance_profile_version (
    id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    profile_id uuid NOT NULL REFERENCES compliance_profile(id) ON DELETE RESTRICT,
    version integer NOT NULL CHECK (version > 0),
    standard_code varchar(64) NOT NULL,
    name varchar(200) NOT NULL,
    description varchar(1000) NOT NULL DEFAULT '',
    status varchar(32) NOT NULL CHECK (
        status IN ('DRAFT', 'PENDING_APPROVAL', 'PUBLISHED')
    ),
    tailoring jsonb NOT NULL,
    rendered_rules jsonb NOT NULL DEFAULT '[]'::jsonb,
    created_by varchar(200) NOT NULL,
    published_by varchar(200),
    published_at timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT uk_compliance_profile_version UNIQUE (profile_id, version),
    CONSTRAINT ck_compliance_profile_tailoring CHECK (jsonb_typeof(tailoring) = 'object'),
    CONSTRAINT ck_compliance_profile_rules CHECK (jsonb_typeof(rendered_rules) = 'array')
);

CREATE INDEX IF NOT EXISTS idx_compliance_profile_version_scope
    ON compliance_profile_version (tenant_id, region_id, profile_id, version DESC);

CREATE OR REPLACE FUNCTION reject_compliance_template_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'compliance_rule_template is immutable';
END;
$$;

DROP TRIGGER IF EXISTS trg_compliance_template_immutable ON compliance_rule_template;
CREATE TRIGGER trg_compliance_template_immutable
BEFORE UPDATE OR DELETE ON compliance_rule_template
FOR EACH ROW EXECUTE FUNCTION reject_compliance_template_mutation();

CREATE OR REPLACE FUNCTION reject_compliance_profile_version_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'compliance_profile_version cannot be deleted';
    END IF;
    IF OLD.tenant_id <> NEW.tenant_id
        OR OLD.region_id <> NEW.region_id
        OR OLD.profile_id <> NEW.profile_id
        OR OLD.version <> NEW.version
        OR OLD.standard_code <> NEW.standard_code
        OR OLD.tailoring IS DISTINCT FROM NEW.tailoring
        OR OLD.created_by <> NEW.created_by
        OR OLD.created_at <> NEW.created_at THEN
        RAISE EXCEPTION 'compliance_profile_version snapshot is immutable';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_compliance_profile_version_immutable ON compliance_profile_version;
CREATE TRIGGER trg_compliance_profile_version_immutable
BEFORE UPDATE OR DELETE ON compliance_profile_version
FOR EACH ROW EXECUTE FUNCTION reject_compliance_profile_version_mutation();

ALTER TABLE compliance_profile ENABLE ROW LEVEL SECURITY;
ALTER TABLE compliance_profile FORCE ROW LEVEL SECURITY;
ALTER TABLE compliance_profile_version ENABLE ROW LEVEL SECURITY;
ALTER TABLE compliance_profile_version FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_region_isolation ON compliance_profile
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid);

CREATE POLICY tenant_region_isolation ON compliance_profile_version
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid);

COMMENT ON TABLE compliance_standard IS
    'M4-03 合规标准目录（L1 公开）：等保2.0/CIS/ISO 27001 标准与版本';
COMMENT ON TABLE compliance_clause IS
    'M4-03 标准条款（L1 公开）：控制域、要求与基线级别';
COMMENT ON TABLE compliance_rule_template IS
    'M4-03 条款到规则模板映射（L1 公开）：版本不可变，rule_dsl 含参数占位符并复用规则 DSL 校验';
COMMENT ON COLUMN compliance_rule_template.rule_dsl IS
    '规则 DSL 模板 JSON（可含参数占位符），发布时渲染并走规则校验/审批/灰度/回滚';
COMMENT ON COLUMN compliance_rule_template.default_params IS
    '模板默认参数，与 Profile 裁剪参数合并后渲染规则 DSL';
COMMENT ON TABLE compliance_profile IS
    'M4-03 租户区域合规裁剪 Profile（RLS 隔离）：引用标准并维护最新版本号';
COMMENT ON TABLE compliance_profile_version IS
    'M4-03 Profile 不可变版本快照：裁剪项（含排除原因）、发布状态与规则版本追溯';
COMMENT ON COLUMN compliance_profile_version.tailoring IS
    '裁剪快照 {items:[{clauseId,templateKey,templateVersion,included,reason,params}]}';
COMMENT ON COLUMN compliance_profile_version.rendered_rules IS
    '已发布规则追踪 [{ruleId,clauseId,templateKey,templateVersion,ruleVersion,checksum,releaseId,releaseStatus}]';
