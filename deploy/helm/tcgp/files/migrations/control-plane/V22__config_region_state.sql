-- FR-GOV-05 配置灰度/增量下发对账：INCREMENTAL 与 CANARY 均要求 1-100 比例，并新增区域实际生效配置状态表。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

ALTER TABLE config_version DROP CONSTRAINT IF EXISTS ck_config_canary;
ALTER TABLE config_version ADD CONSTRAINT ck_config_canary CHECK (
    (rollout_mode IN ('CANARY', 'INCREMENTAL') AND canary_percent IS NOT NULL)
    OR (rollout_mode NOT IN ('CANARY', 'INCREMENTAL') AND canary_percent IS NULL)
);

CREATE TABLE IF NOT EXISTS config_region_state (
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    config_id uuid NOT NULL,
    type varchar(64) NOT NULL,
    scope varchar(128) NOT NULL,
    version integer NOT NULL CHECK (version > 0),
    checksum varchar(64) NOT NULL,
    rollout_mode varchar(16) NOT NULL DEFAULT 'FULL',
    canary_percent integer CHECK (canary_percent IS NULL OR canary_percent BETWEEN 1 AND 100),
    rollout_summary varchar(256) NOT NULL DEFAULT '',
    reported_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, region_id, type, scope)
);

CREATE INDEX IF NOT EXISTS idx_config_region_state_reported
    ON config_region_state (tenant_id, region_id, reported_at DESC);

COMMENT ON TABLE config_region_state IS '区域数据面实际生效配置版本与灰度进度，用于控制面对账（FR-GOV-05）';
COMMENT ON COLUMN config_region_state.rollout_summary IS '实际生效灰度摘要，如 CANARY:30%;bucketing=device 或 group 选择结果';
