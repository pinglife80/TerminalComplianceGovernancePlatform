-- M3 告警静默/维护窗口管理（FR-ALT-03、系统设计 §5.8）：窗口内保留告警与事件，延迟通知到窗口结束补发。
CREATE TABLE alert_maintenance_window (
    window_id varchar(64) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    name varchar(128) NOT NULL,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    sources jsonb NOT NULL DEFAULT '[]'::jsonb,
    levels jsonb NOT NULL DEFAULT '[]'::jsonb,
    kinds jsonb NOT NULL DEFAULT '[]'::jsonb,
    note varchar(500) NOT NULL DEFAULT '',
    created_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, region_id, window_id),
    CONSTRAINT ck_alert_mw_id CHECK (window_id ~ '^[A-Za-z0-9_-]{1,64}$'),
    CONSTRAINT ck_alert_mw_window CHECK (ends_at > starts_at)
);

CREATE INDEX idx_alert_mw_scope
    ON alert_maintenance_window (tenant_id, region_id, starts_at, ends_at);

COMMENT ON TABLE alert_maintenance_window IS '告警静默/维护窗口：按租户/区域隔离，窗口内延迟通知并在结束后补发摘要';
COMMENT ON COLUMN alert_maintenance_window.sources IS '可选来源过滤（JSON 数组，空数组表示全部来源）';
COMMENT ON COLUMN alert_maintenance_window.levels IS '可选级别过滤（JSON 数组，空数组表示全部级别）';
COMMENT ON COLUMN alert_maintenance_window.kinds IS '可选告警类型过滤（JSON 数组，空数组表示全部类型）';

ALTER TABLE alert_maintenance_window ENABLE ROW LEVEL SECURITY;
ALTER TABLE alert_maintenance_window FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_alert_mw_tenant_region ON alert_maintenance_window
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );
