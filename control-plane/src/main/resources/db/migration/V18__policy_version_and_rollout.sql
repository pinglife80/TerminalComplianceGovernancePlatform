-- FR-GOV-05 策略版本化、全量/增量/灰度/定时下发与对账：
-- 策略增加下发模式字段，新增不可变策略版本快照表与区域实际版本对账表。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

ALTER TABLE policy
    ADD COLUMN IF NOT EXISTS rollout_mode varchar(32) NOT NULL DEFAULT 'FULL',
    ADD COLUMN IF NOT EXISTS canary_percent integer;

ALTER TABLE policy DROP CONSTRAINT IF EXISTS ck_policy_rollout_mode;
ALTER TABLE policy
    ADD CONSTRAINT ck_policy_rollout_mode CHECK (rollout_mode IN
        ('FULL', 'INCREMENTAL', 'CANARY', 'SCHEDULED'));

ALTER TABLE policy DROP CONSTRAINT IF EXISTS ck_policy_canary_percent;
ALTER TABLE policy
    ADD CONSTRAINT ck_policy_canary_percent CHECK (
        canary_percent IS NULL OR (canary_percent >= 1 AND canary_percent <= 100));

ALTER TABLE policy DROP CONSTRAINT IF EXISTS ck_policy_canary_scope;
ALTER TABLE policy
    ADD CONSTRAINT ck_policy_canary_scope CHECK (
        (canary_percent IS NULL OR rollout_mode IN ('CANARY', 'INCREMENTAL'))
        AND (rollout_mode NOT IN ('CANARY', 'INCREMENTAL') OR canary_percent IS NOT NULL));

CREATE TABLE policy_version (
    tenant_id uuid NOT NULL,
    policy_id uuid NOT NULL,
    version integer NOT NULL CHECK (version > 0),
    name varchar(128) NOT NULL,
    description varchar(512) NOT NULL DEFAULT '',
    priority integer NOT NULL,
    action_type varchar(32) NOT NULL,
    action_target varchar(128) NOT NULL DEFAULT '',
    require_approval boolean,
    match_rule_ids jsonb NOT NULL DEFAULT '[]'::jsonb,
    match_risk_levels jsonb NOT NULL DEFAULT '[]'::jsonb,
    status varchar(16) NOT NULL,
    rollout_mode varchar(32) NOT NULL DEFAULT 'FULL',
    canary_percent integer,
    bindings jsonb NOT NULL DEFAULT '[]'::jsonb,
    created_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, policy_id, version),
    CONSTRAINT fk_policy_version_policy FOREIGN KEY (tenant_id, policy_id)
        REFERENCES policy (tenant_id, policy_id) ON DELETE CASCADE
);

CREATE INDEX idx_policy_version_policy
    ON policy_version (tenant_id, policy_id, version DESC);

ALTER TABLE policy_version ENABLE ROW LEVEL SECURITY;
ALTER TABLE policy_version FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON policy_version
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

CREATE TABLE policy_region_state (
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    policy_id uuid NOT NULL,
    device_group varchar(64) NOT NULL DEFAULT '*',
    version integer NOT NULL CHECK (version > 0),
    reported_at timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, region_id, policy_id, device_group),
    CONSTRAINT fk_policy_region_state_policy FOREIGN KEY (tenant_id, policy_id)
        REFERENCES policy (tenant_id, policy_id) ON DELETE CASCADE
);

ALTER TABLE policy_region_state ENABLE ROW LEVEL SECURITY;
ALTER TABLE policy_region_state FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_region_isolation ON policy_region_state
    USING (
        tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid
    );

COMMENT ON COLUMN policy.rollout_mode IS 'FR-GOV-05 策略下发模式：FULL/INCREMENTAL/CANARY/SCHEDULED';
COMMENT ON COLUMN policy.canary_percent IS '灰度或增量下发比例 1-100，仅 CANARY/INCREMENTAL 适用';
COMMENT ON TABLE policy_version IS 'FR-GOV-05 不可变策略版本快照（创建/更新/绑定/回滚均写版本）';
COMMENT ON TABLE policy_region_state IS 'FR-GOV-05 区域数据面实际生效策略版本，用于对账';
