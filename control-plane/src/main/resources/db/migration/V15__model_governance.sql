-- M4-02 行为基线与模型治理（FR-AI-02/03/04、系统设计 §5.10/§6.2）：
-- 模型版本注册（不可覆盖）、按设备组灰度路由与回滚、漂移记录；按租户与区域 RLS 隔离。
-- 仅保存模型元数据、签名、指标与脱敏分组信息，不保存训练明细与 L3 明文。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE IF NOT EXISTS model_version (
    id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    name varchar(128) NOT NULL,
    version integer NOT NULL CHECK (version > 0),
    group_key varchar(200) NOT NULL,
    feature_version varchar(64) NOT NULL,
    training_range jsonb NOT NULL DEFAULT '{}'::jsonb,
    metrics jsonb NOT NULL DEFAULT '{}'::jsonb,
    checksum varchar(64) NOT NULL CHECK (checksum ~ '^[0-9a-f]{64}$'),
    signature varchar(512) NOT NULL,
    owner varchar(128) NOT NULL,
    status varchar(16) NOT NULL CHECK (
        status IN ('CANDIDATE', 'CANARY', 'PRODUCTION', 'RETIRED')
    ),
    model_card jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT uk_model_version UNIQUE (tenant_id, region_id, name, version),
    CONSTRAINT ck_model_version_name CHECK (name ~ '^[a-z][a-z0-9._-]{1,127}$')
);

CREATE INDEX IF NOT EXISTS idx_model_version_scope_name
    ON model_version (tenant_id, region_id, name, version DESC);

CREATE TABLE IF NOT EXISTS model_routing (
    id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    name varchar(128) NOT NULL,
    production_version integer,
    previous_production_version integer,
    canary_version integer,
    canary_device_groups jsonb NOT NULL DEFAULT '[]'::jsonb,
    canary_percent integer CHECK (canary_percent IS NULL OR canary_percent BETWEEN 1 AND 100),
    updated_by varchar(128) NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT uk_model_routing_scope_name UNIQUE (tenant_id, region_id, name),
    CONSTRAINT ck_model_routing_groups CHECK (jsonb_typeof(canary_device_groups) = 'array')
);

CREATE TABLE IF NOT EXISTS model_drift_record (
    id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    name varchar(128) NOT NULL,
    version integer NOT NULL CHECK (version > 0),
    psi double precision NOT NULL CHECK (psi >= 0),
    kl double precision NOT NULL CHECK (kl >= 0),
    threshold_psi double precision NOT NULL CHECK (threshold_psi >= 0),
    threshold_kl double precision NOT NULL CHECK (threshold_kl >= 0),
    feature_version varchar(64) NOT NULL,
    breached boolean NOT NULL,
    action varchar(32) NOT NULL CHECK (action IN ('NONE', 'ALERT', 'ROLLBACK', 'ROLLBACK_CANARY')),
    rolled_back boolean NOT NULL,
    active_version integer,
    actor varchar(128) NOT NULL,
    recorded_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_model_drift_scope_name_time
    ON model_drift_record (tenant_id, region_id, name, recorded_at DESC);

CREATE OR REPLACE FUNCTION reject_model_version_metadata_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'model_version cannot be deleted';
    END IF;
    IF OLD.tenant_id <> NEW.tenant_id
        OR OLD.region_id <> NEW.region_id
        OR OLD.name <> NEW.name
        OR OLD.version <> NEW.version
        OR OLD.group_key <> NEW.group_key
        OR OLD.feature_version <> NEW.feature_version
        OR OLD.training_range IS DISTINCT FROM NEW.training_range
        OR OLD.metrics IS DISTINCT FROM NEW.metrics
        OR OLD.checksum <> NEW.checksum
        OR OLD.signature <> NEW.signature
        OR OLD.owner <> NEW.owner
        OR OLD.model_card IS DISTINCT FROM NEW.model_card
        OR OLD.created_by <> NEW.created_by
        OR OLD.created_at <> NEW.created_at THEN
        RAISE EXCEPTION 'model_version metadata is immutable';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_model_version_immutable ON model_version;
CREATE TRIGGER trg_model_version_immutable
BEFORE UPDATE OR DELETE ON model_version
FOR EACH ROW EXECUTE FUNCTION reject_model_version_metadata_mutation();

CREATE OR REPLACE FUNCTION reject_model_drift_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'model_drift_record is append-only';
END;
$$;

DROP TRIGGER IF EXISTS trg_model_drift_immutable ON model_drift_record;
CREATE TRIGGER trg_model_drift_immutable
BEFORE UPDATE OR DELETE ON model_drift_record
FOR EACH ROW EXECUTE FUNCTION reject_model_drift_mutation();

ALTER TABLE model_version ENABLE ROW LEVEL SECURITY;
ALTER TABLE model_version FORCE ROW LEVEL SECURITY;
ALTER TABLE model_routing ENABLE ROW LEVEL SECURITY;
ALTER TABLE model_routing FORCE ROW LEVEL SECURITY;
ALTER TABLE model_drift_record ENABLE ROW LEVEL SECURITY;
ALTER TABLE model_drift_record FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_region_isolation ON model_version
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid);

CREATE POLICY tenant_region_isolation ON model_routing
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid);

CREATE POLICY tenant_region_isolation ON model_drift_record
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid);

COMMENT ON TABLE model_version IS
    'M4-02 行为基线模型版本：不可覆盖元数据、签名、指标与模型卡（不含训练明细/L3）';
COMMENT ON TABLE model_routing IS
    'M4-02 模型路由：当前/上一生产版本、灰度版本与设备组/比例；保证同一设备组仅一个告警版本';
COMMENT ON TABLE model_drift_record IS
    'M4-02 漂移记录：PSI/KL、阈值、越界动作与自动回滚结果（追加不可变）';
