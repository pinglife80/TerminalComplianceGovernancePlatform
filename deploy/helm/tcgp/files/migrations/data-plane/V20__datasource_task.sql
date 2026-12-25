-- 数据源与采集任务管理（FR-ING-04/06/07、系统设计 §5.1/§6.2）：
-- 数据源协议/模式/限流配置、采集任务 Cron 与批量参数、执行记录与失败重试；按租户/区域 RLS 隔离。
CREATE TABLE datasource (
    datasource_id varchar(64) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    name varchar(128) NOT NULL,
    protocol varchar(32) NOT NULL CHECK (
        protocol IN (
            'SYSLOG', 'SNMP', 'DHCP', 'DNS', 'RADIUS', 'TACACS', 'NETFLOW', 'LDAP',
            'HTTP_PULL', 'WEBHOOK', 'PROMETHEUS', 'OTEL', 'FILEBEAT', 'ZEEK', 'SURICATA', 'CUSTOM'
        )
    ),
    mode varchar(16) NOT NULL CHECK (mode IN ('PULL', 'PUSH', 'HYBRID')),
    endpoint varchar(512) NOT NULL DEFAULT '',
    source_id varchar(128) NOT NULL,
    description varchar(512) NOT NULL DEFAULT '',
    rate_per_second double precision NOT NULL DEFAULT 1000 CHECK (rate_per_second > 0),
    burst integer NOT NULL DEFAULT 1000 CHECK (burst > 0),
    max_in_flight integer NOT NULL DEFAULT 256 CHECK (max_in_flight > 0),
    config jsonb NOT NULL DEFAULT '{}'::jsonb,
    enabled boolean NOT NULL DEFAULT true,
    created_by varchar(128) NOT NULL,
    updated_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    revision integer NOT NULL DEFAULT 1 CHECK (revision > 0),
    PRIMARY KEY (tenant_id, region_id, datasource_id),
    CONSTRAINT ck_datasource_id CHECK (datasource_id ~ '^[A-Za-z0-9_-]{1,64}$'),
    CONSTRAINT ck_datasource_source CHECK (source_id ~ '^[A-Za-z0-9_.:-]{1,128}$')
);

CREATE INDEX idx_datasource_scope ON datasource (tenant_id, region_id, name, datasource_id);

CREATE TABLE collection_task (
    task_id varchar(64) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    datasource_id varchar(64) NOT NULL,
    name varchar(128) NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    cron varchar(128) NOT NULL,
    timezone varchar(64) NOT NULL DEFAULT 'UTC',
    batch_params jsonb NOT NULL DEFAULT '{}'::jsonb,
    next_run_at timestamptz,
    last_run_at timestamptz,
    last_status varchar(16) NOT NULL DEFAULT '',
    created_by varchar(128) NOT NULL,
    updated_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    revision integer NOT NULL DEFAULT 1 CHECK (revision > 0),
    PRIMARY KEY (tenant_id, region_id, task_id),
    CONSTRAINT ck_collection_task_id CHECK (task_id ~ '^[A-Za-z0-9_-]{1,64}$'),
    CONSTRAINT fk_collection_task_datasource FOREIGN KEY (tenant_id, region_id, datasource_id)
        REFERENCES datasource (tenant_id, region_id, datasource_id) ON DELETE RESTRICT
);

CREATE INDEX idx_collection_task_due
    ON collection_task (tenant_id, region_id, enabled, next_run_at);
CREATE INDEX idx_collection_task_datasource
    ON collection_task (tenant_id, region_id, datasource_id, created_at);

CREATE TABLE collection_task_run (
    run_id varchar(64) NOT NULL,
    task_id varchar(64) NOT NULL,
    datasource_id varchar(64) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    trigger varchar(16) NOT NULL CHECK (trigger IN ('MANUAL', 'SCHEDULED', 'RETRY')),
    status varchar(16) NOT NULL CHECK (status IN ('SUCCEEDED', 'FAILED')),
    attempt integer NOT NULL DEFAULT 1 CHECK (attempt BETWEEN 1 AND 3),
    retry_of varchar(64) NOT NULL DEFAULT '',
    started_at timestamptz NOT NULL,
    finished_at timestamptz NOT NULL,
    duration_ms bigint NOT NULL DEFAULT 0,
    events_ingested integer NOT NULL DEFAULT 0 CHECK (events_ingested >= 0),
    summary varchar(512) NOT NULL DEFAULT '',
    error_code varchar(64) NOT NULL DEFAULT '',
    error_message varchar(512) NOT NULL DEFAULT '',
    actor varchar(128) NOT NULL,
    PRIMARY KEY (tenant_id, region_id, task_id, run_id),
    CONSTRAINT fk_collection_task_run_task FOREIGN KEY (tenant_id, region_id, task_id)
        REFERENCES collection_task (tenant_id, region_id, task_id) ON DELETE RESTRICT
);

CREATE INDEX idx_collection_task_run_scope
    ON collection_task_run (tenant_id, region_id, task_id, started_at DESC);

COMMENT ON TABLE datasource IS '数据源配置：协议/采集模式/端点/限流参数/协议配置；禁止保存凭据或密钥';
COMMENT ON TABLE collection_task IS '采集任务：Cron 与批量参数、启停、下次调度与最近执行状态';
COMMENT ON TABLE collection_task_run IS '采集任务执行记录：状态/耗时/入库统计/安全错误摘要/失败重试链';

ALTER TABLE datasource ENABLE ROW LEVEL SECURITY;
ALTER TABLE datasource FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_datasource_tenant_region ON datasource
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

ALTER TABLE collection_task ENABLE ROW LEVEL SECURITY;
ALTER TABLE collection_task FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_collection_task_tenant_region ON collection_task
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

ALTER TABLE collection_task_run ENABLE ROW LEVEL SECURITY;
ALTER TABLE collection_task_run FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_collection_task_run_tenant_region ON collection_task_run
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );
