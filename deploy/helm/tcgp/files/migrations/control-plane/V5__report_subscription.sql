-- M3-08 报表与订阅：区域聚合快照、定时订阅与投递运行记录。
-- 仅保存聚合指标与订阅配置，不保存设备/IP/MAC/主机名等明细；不新增跨租户数据域。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE report_snapshot (
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    timezone_name varchar(64) NOT NULL,
    window_from timestamptz NOT NULL,
    window_to timestamptz NOT NULL,
    generated_at timestamptz NOT NULL,
    captured_at timestamptz NOT NULL,
    metrics jsonb NOT NULL,
    PRIMARY KEY (tenant_id, region_id),
    CONSTRAINT ck_report_snapshot_window CHECK (window_to >= window_from)
);

COMMENT ON TABLE report_snapshot IS '区域聚合报表快照；仅聚合指标，供同租户区域对比，不保存明细与 L3 明文';
COMMENT ON COLUMN report_snapshot.timezone_name IS '报表展示时区（IANA），默认 Asia/Shanghai';
COMMENT ON COLUMN report_snapshot.metrics IS '聚合指标 JSON（合规率/覆盖率/处置率/误报率与告警计数），不含设备明细';
COMMENT ON COLUMN report_snapshot.captured_at IS '控制面捕获快照时间（UTC）';

CREATE TABLE report_subscription (
    subscription_id varchar(64) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    name varchar(128) NOT NULL,
    schedule varchar(16) NOT NULL CHECK (schedule IN ('HOURLY', 'DAILY', 'WEEKLY')),
    timezone_name varchar(64) NOT NULL,
    rule_id varchar(128),
    channel varchar(16) NOT NULL CHECK (channel IN ('LOG', 'WEBHOOK')),
    target varchar(512),
    enabled boolean NOT NULL DEFAULT true,
    created_by varchar(128) NOT NULL,
    updated_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    next_run_at timestamptz,
    last_run_at timestamptz,
    last_run_status varchar(16) CHECK (
        last_run_status IS NULL
        OR last_run_status IN ('RUNNING', 'SUCCEEDED', 'RETRYING', 'FAILED')
    ),
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    PRIMARY KEY (tenant_id, region_id, subscription_id),
    CONSTRAINT ck_report_subscription_target CHECK (
        (channel = 'LOG' AND target IS NULL)
        OR (channel = 'WEBHOOK' AND target IS NOT NULL AND length(target) > 0)
    )
);

CREATE INDEX idx_report_subscription_due
    ON report_subscription (next_run_at, subscription_id)
    WHERE enabled;

COMMENT ON TABLE report_subscription IS '报表订阅配置；按租户/区域隔离，可定时投递聚合报表';
COMMENT ON COLUMN report_subscription.channel IS '投递通道：LOG 仅写日志摘要；WEBHOOK 投递聚合 JSON（开发态投递替身）';
COMMENT ON COLUMN report_subscription.target IS 'WEBHOOK 投递地址；LOG 通道为空；禁止写入凭证明文';
COMMENT ON COLUMN report_subscription.next_run_at IS '下一次计划投递时间（UTC）';

CREATE TABLE report_subscription_run (
    run_id varchar(64) NOT NULL,
    subscription_id varchar(64) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    trigger_type varchar(16) NOT NULL CHECK (trigger_type IN ('SCHEDULE', 'MANUAL')),
    status varchar(16) NOT NULL CHECK (status IN ('RUNNING', 'SUCCEEDED', 'RETRYING', 'FAILED')),
    attempt integer NOT NULL DEFAULT 1 CHECK (attempt >= 1),
    max_attempts integer NOT NULL DEFAULT 3 CHECK (max_attempts >= 1),
    next_attempt_at timestamptz,
    window_from timestamptz NOT NULL,
    window_to timestamptz NOT NULL,
    timezone_name varchar(64) NOT NULL,
    captured_at timestamptz NOT NULL,
    completed_at timestamptz,
    last_error varchar(512),
    summary jsonb,
    created_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, region_id, run_id),
    CONSTRAINT fk_report_run_subscription FOREIGN KEY (tenant_id, region_id, subscription_id)
        REFERENCES report_subscription (tenant_id, region_id, subscription_id) ON DELETE CASCADE,
    CONSTRAINT ck_report_run_window CHECK (window_to >= window_from)
);

CREATE INDEX idx_report_subscription_run_due
    ON report_subscription_run (next_attempt_at, run_id)
    WHERE status = 'RETRYING';
CREATE INDEX idx_report_subscription_run_list
    ON report_subscription_run (tenant_id, region_id, subscription_id, created_at DESC);

COMMENT ON TABLE report_subscription_run IS '报表订阅投递运行记录；失败重试状态、错误摘要与聚合指标快照';
COMMENT ON COLUMN report_subscription_run.last_error IS '已脱敏失败摘要，不包含 L3 明文、凭证或完整投递地址';
COMMENT ON COLUMN report_subscription_run.summary IS '成功投递时的聚合指标快照；不含明细';
