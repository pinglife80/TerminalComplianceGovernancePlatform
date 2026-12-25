-- FR-ALT-03 告警聚合：记录来源事件键到告警的映射，保证重复同步幂等，
-- 并支持同设备同规则同告警维度在聚合窗口内合并计数。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

-- 事件顺序号：同一事务/同一时间戳内产生的事件（如解封 RESOLVED→CLOSED、
-- 聚合 RECURRED）按插入顺序稳定排序。
ALTER TABLE alert_event ADD COLUMN seq bigserial;
CREATE INDEX idx_alert_event_alert_seq
    ON alert_event (tenant_id, region_id, alert_id, occurred_at, seq);

CREATE TABLE alert_occurrence (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    source_key varchar(256) NOT NULL,
    alert_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT fk_alert_occurrence_alert FOREIGN KEY (alert_id) REFERENCES alert (id)
);

CREATE UNIQUE INDEX uk_alert_occurrence_source
    ON alert_occurrence (tenant_id, region_id, source_key);
CREATE INDEX idx_alert_occurrence_alert
    ON alert_occurrence (tenant_id, region_id, alert_id);

ALTER TABLE alert_occurrence ENABLE ROW LEVEL SECURITY;
ALTER TABLE alert_occurrence FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_alert_occurrence_tenant_region ON alert_occurrence
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

COMMENT ON TABLE alert_occurrence IS '告警来源事件键幂等映射；用于聚合窗口内合并计数与重复同步去重';
COMMENT ON COLUMN alert_occurrence.source_key IS '来源事件唯一键（如 action-alert:<commandId>:<kind>），禁止包含 L3 明文';
