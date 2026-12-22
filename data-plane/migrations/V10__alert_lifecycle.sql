-- M2-04 #190/#204：区域告警生命周期、事件与通知重试。仅新增，不修改 V1-V9。

CREATE TABLE alert (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    alert_id varchar(128) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    source varchar(32) NOT NULL
        CHECK (source IN (
            'ENFORCEMENT', 'RECONCILIATION', 'DELIVERY', 'CERTIFICATE',
            'CAPACITY', 'INGEST', 'AUDIT', 'PLATFORM'
        )),
    kind varchar(64) NOT NULL,
    level varchar(16) NOT NULL CHECK (level IN ('LOW', 'MEDIUM', 'HIGH', 'CRITICAL')),
    state varchar(16) NOT NULL DEFAULT 'NEW'
        CHECK (state IN ('NEW', 'ACKNOWLEDGED', 'ESCALATED', 'RESOLVED', 'CLOSED')),
    title varchar(200) NOT NULL,
    message varchar(1000) NOT NULL,
    device_id_hash bytea,
    rule_id varchar(128),
    command_id varchar(128),
    dedup_key varchar(256) NOT NULL,
    occurrences integer NOT NULL DEFAULT 1 CHECK (occurrences > 0),
    owner varchar(128),
    acknowledged_by varchar(128),
    acknowledged_at timestamptz,
    escalated_by varchar(128),
    escalated_at timestamptz,
    escalation_count integer NOT NULL DEFAULT 0 CHECK (escalation_count >= 0),
    resolved_by varchar(128),
    resolved_at timestamptz,
    closed_by varchar(128),
    closed_at timestamptz,
    first_seen_at timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_by varchar(128) NOT NULL DEFAULT 'system',
    updated_by varchar(128) NOT NULL DEFAULT 'system',
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    CONSTRAINT ck_alert_device_hmac_len
        CHECK (device_id_hash IS NULL OR octet_length(device_id_hash) = 32),
    CONSTRAINT ck_alert_seen_window CHECK (last_seen_at >= first_seen_at)
);

CREATE UNIQUE INDEX uk_alert_alert_id
    ON alert (tenant_id, region_id, alert_id);
CREATE INDEX idx_alert_state_level
    ON alert (tenant_id, region_id, state, level, created_at DESC);
CREATE INDEX idx_alert_dedup
    ON alert (tenant_id, region_id, dedup_key, last_seen_at DESC);
CREATE INDEX idx_alert_created
    ON alert (tenant_id, region_id, created_at DESC);

COMMENT ON TABLE alert IS '区域告警生命周期记录；状态 NEW/ACKNOWLEDGED/ESCALATED/RESOLVED/CLOSED';
COMMENT ON COLUMN alert.dedup_key IS '去重键；活跃告警重复上报按去重键聚合计数';
COMMENT ON COLUMN alert.device_id_hash IS '设备 HMAC-SHA256（32 字节），禁止明文 MAC/IP';
COMMENT ON COLUMN alert.message IS '脱敏摘要，禁止包含 L3 明文、凭证与内部地址';

CREATE TABLE alert_event (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    alert_id uuid NOT NULL,
    event_type varchar(32) NOT NULL
        CHECK (event_type IN (
            'CREATED', 'RECURRED', 'ACKNOWLEDGED', 'ESCALATED',
            'RESOLVED', 'CLOSED', 'NOTIFICATION_FAILED'
        )),
    from_state varchar(16),
    to_state varchar(16) NOT NULL,
    actor varchar(128) NOT NULL,
    note varchar(500) NOT NULL DEFAULT '',
    trace_id varchar(64),
    occurred_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT fk_alert_event_alert FOREIGN KEY (alert_id) REFERENCES alert (id)
);

CREATE INDEX idx_alert_event_alert
    ON alert_event (tenant_id, region_id, alert_id, occurred_at, id);
CREATE INDEX idx_alert_event_time
    ON alert_event (tenant_id, region_id, occurred_at DESC);

COMMENT ON TABLE alert_event IS '告警状态迁移与聚合事件，供审计与详情查询';

CREATE TABLE alert_notification (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    alert_id uuid NOT NULL,
    alert_event_id uuid,
    channel varchar(32) NOT NULL,
    target varchar(256),
    state varchar(16) NOT NULL DEFAULT 'PENDING'
        CHECK (state IN ('PENDING', 'SENT', 'FAILED', 'DROPPED')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    max_attempts integer NOT NULL DEFAULT 3 CHECK (max_attempts > 0),
    next_attempt_at timestamptz,
    lease_owner varchar(128),
    lease_until timestamptz,
    last_error varchar(500),
    payload jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    sent_at timestamptz,
    CONSTRAINT fk_alert_notification_alert FOREIGN KEY (alert_id) REFERENCES alert (id)
);

CREATE INDEX idx_alert_notification_due
    ON alert_notification (tenant_id, region_id, state, next_attempt_at)
    WHERE state = 'PENDING';
CREATE INDEX idx_alert_notification_alert
    ON alert_notification (tenant_id, region_id, alert_id, created_at DESC);

COMMENT ON TABLE alert_notification IS '告警通知持久化重试任务；失败重试后降级并保留错误摘要';

ALTER TABLE alert ENABLE ROW LEVEL SECURITY;
ALTER TABLE alert FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_alert_tenant_region ON alert
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

ALTER TABLE alert_event ENABLE ROW LEVEL SECURITY;
ALTER TABLE alert_event FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_alert_event_tenant_region ON alert_event
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

ALTER TABLE alert_notification ENABLE ROW LEVEL SECURITY;
ALTER TABLE alert_notification FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_alert_notification_tenant_region ON alert_notification
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );
