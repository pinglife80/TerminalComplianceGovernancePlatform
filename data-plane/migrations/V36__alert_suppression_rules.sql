-- FR-ALT-03 告警可配置抑制规则：按设备、规则、动作维度抑制通知，保留告警记录与审计；
-- 并补充 alert.action_type 供动作维度匹配与展示。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

ALTER TABLE alert
    ADD COLUMN IF NOT EXISTS action_type varchar(64) NOT NULL DEFAULT '';

CREATE TABLE alert_suppression_rule (
    suppression_id varchar(64) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    name varchar(128) NOT NULL,
    device_id_hash bytea,
    rule_id varchar(128),
    action_type varchar(64),
    sources jsonb NOT NULL DEFAULT '[]'::jsonb,
    levels jsonb NOT NULL DEFAULT '[]'::jsonb,
    kinds jsonb NOT NULL DEFAULT '[]'::jsonb,
    enabled boolean NOT NULL DEFAULT true,
    starts_at timestamptz,
    ends_at timestamptz,
    note varchar(500) NOT NULL DEFAULT '',
    created_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, region_id, suppression_id),
    CONSTRAINT ck_alert_suppression_id CHECK (suppression_id ~ '^[A-Za-z0-9_-]{1,64}$'),
    CONSTRAINT ck_alert_suppression_device_hash CHECK (
        device_id_hash IS NULL OR octet_length(device_id_hash) = 32
    ),
    CONSTRAINT ck_alert_suppression_dimension CHECK (
        device_id_hash IS NOT NULL OR COALESCE(rule_id, '') <> '' OR COALESCE(action_type, '') <> ''
    ),
    CONSTRAINT ck_alert_suppression_window CHECK (
        starts_at IS NULL OR ends_at IS NULL OR ends_at > starts_at
    )
);

CREATE INDEX idx_alert_suppression_scope
    ON alert_suppression_rule (tenant_id, region_id, enabled, starts_at, ends_at);

COMMENT ON TABLE alert_suppression_rule IS
    '告警抑制规则（FR-ALT-03）：按设备/规则/动作维度抑制通知，告警与审计仍保留';
COMMENT ON COLUMN alert_suppression_rule.device_id_hash IS '设备 HMAC-SHA256（32 字节），禁止明文 MAC/IP';
COMMENT ON COLUMN alert_suppression_rule.action_type IS '动作类型维度（如 BLOCK/QUARANTINE），空表示不限';
COMMENT ON COLUMN alert_suppression_rule.sources IS '可选来源过滤（JSON 数组，空数组表示全部来源）';
COMMENT ON COLUMN alert_suppression_rule.levels IS '可选级别过滤（JSON 数组，空数组表示全部级别）';
COMMENT ON COLUMN alert_suppression_rule.kinds IS '可选告警类型过滤（JSON 数组，空数组表示全部类型）';
COMMENT ON COLUMN alert.action_type IS '告警关联动作类型（来自处置动作或内部记录），空表示无';

ALTER TABLE alert_suppression_rule ENABLE ROW LEVEL SECURITY;
ALTER TABLE alert_suppression_rule FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_alert_suppression_rule_tenant_region ON alert_suppression_rule
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );
