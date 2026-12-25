-- 策略模型与区域绑定（FR-POL-01/02、系统设计 §5.6/§6.2/§7.1）。
-- 策略定义对谁、在哪个区域、命中哪些规则/风险级别后执行什么动作与审批约束；优先级数值小者优先。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE policy (
    policy_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    name varchar(128) NOT NULL,
    description varchar(512) NOT NULL DEFAULT '',
    priority integer NOT NULL CHECK (priority BETWEEN 1 AND 1000),
    action_type varchar(32) NOT NULL CHECK (
        action_type IN ('INHERIT', 'ALLOW', 'BLOCK', 'QUARANTINE', 'RATE_LIMIT', 'PORT_ISOLATE', 'VLAN_MOVE')
    ),
    action_target varchar(128) NOT NULL DEFAULT '',
    require_approval boolean,
    match_rule_ids jsonb NOT NULL DEFAULT '[]'::jsonb,
    match_risk_levels jsonb NOT NULL DEFAULT '[]'::jsonb,
    status varchar(16) NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'DISABLED')),
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    created_by varchar(128) NOT NULL,
    updated_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT uq_policy_tenant UNIQUE (tenant_id, policy_id),
    CONSTRAINT ck_policy_action_target CHECK (
        action_type NOT IN ('INHERIT', 'ALLOW') OR action_target = ''
    ),
    CONSTRAINT ck_policy_allow_approval CHECK (
        action_type <> 'ALLOW' OR require_approval IS NULL OR require_approval = false
    )
);

CREATE INDEX idx_policy_scope ON policy (tenant_id, status, priority, updated_at DESC);

CREATE TABLE policy_binding (
    tenant_id uuid NOT NULL,
    policy_id uuid NOT NULL,
    region_id uuid NOT NULL,
    device_group varchar(64) NOT NULL DEFAULT '*',
    effective_from timestamptz,
    effective_until timestamptz,
    PRIMARY KEY (policy_id, region_id, device_group),
    CONSTRAINT fk_policy_binding_policy FOREIGN KEY (tenant_id, policy_id)
        REFERENCES policy (tenant_id, policy_id) ON DELETE CASCADE,
    CONSTRAINT ck_policy_binding_group CHECK (device_group = '*' OR device_group ~ '^[A-Za-z0-9_-]{1,64}$'),
    CONSTRAINT ck_policy_binding_window CHECK (
        effective_from IS NULL OR effective_until IS NULL OR effective_until > effective_from
    )
);

CREATE INDEX idx_policy_binding_region ON policy_binding (tenant_id, region_id, policy_id);

COMMENT ON TABLE policy IS '策略定义：作用域、匹配规则/风险、动作/审批覆盖、优先级与启停状态';
COMMENT ON COLUMN policy.priority IS '优先级，数值小者优先；冲突时拒绝优先于放行，同优先级按最后修改时间';
COMMENT ON COLUMN policy.action_type IS 'INHERIT 继承规则动作；ALLOW 不处置；其余覆盖为指定处置动作';
COMMENT ON COLUMN policy.require_approval IS 'NULL 继承规则审批要求；true/false 覆盖审批要求';
COMMENT ON TABLE policy_binding IS '策略区域与设备组绑定及生效窗口；按租户/区域隔离';
COMMENT ON COLUMN policy_binding.device_group IS '设备组（device.group），* 表示该区域全部设备';
