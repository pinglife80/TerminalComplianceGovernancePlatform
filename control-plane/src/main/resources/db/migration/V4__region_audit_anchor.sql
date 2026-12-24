-- M3-07 区域每日根哈希锚点在控制面的摘要索引；中心只保存摘要，不保存区域审计明细。
-- 设计依据：系统设计 §5.9、§8.6；FR-AUD-04；D5。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE region_audit_anchor (
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    chain_scope varchar(72) NOT NULL,
    anchor_date date NOT NULL,
    chain_length bigint NOT NULL CHECK (chain_length >= 0),
    root_hash varchar(64) NOT NULL CHECK (root_hash ~ '^[0-9a-f]{64}$'),
    object_key text NOT NULL,
    object_checksum varchar(64) NOT NULL CHECK (object_checksum ~ '^[0-9a-f]{64}$'),
    previous_anchor_date date,
    previous_root_hash varchar(64) CHECK (
        previous_root_hash IS NULL OR previous_root_hash ~ '^[0-9a-f]{64}$'
    ),
    anchored_at timestamptz NOT NULL,
    reported_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, chain_scope, anchor_date)
);

CREATE INDEX idx_region_audit_anchor_region
    ON region_audit_anchor (tenant_id, region_id, chain_scope, anchor_date DESC);

COMMENT ON TABLE region_audit_anchor IS '区域每日审计根哈希锚点摘要；中心校验跨日连续性与回退，不保存区域审计明细';
COMMENT ON COLUMN region_audit_anchor.anchor_date IS '锚定日期（UTC，YYYY-MM-DD）';
COMMENT ON COLUMN region_audit_anchor.chain_length IS '锚定时区域审计链长度（序号总数）';
COMMENT ON COLUMN region_audit_anchor.root_hash IS '锚定时链尾记录哈希；空链为全零哈希';
COMMENT ON COLUMN region_audit_anchor.object_key IS '区域 WORM 存储中的锚点对象键，供校验与溯源';
COMMENT ON COLUMN region_audit_anchor.object_checksum IS '锚点对象 SHA-256 校验和';
COMMENT ON COLUMN region_audit_anchor.previous_anchor_date IS '前一锚定日期，用于跨日连续性校验';
COMMENT ON COLUMN region_audit_anchor.previous_root_hash IS '前一锚点根哈希，用于跨日连续性校验';
COMMENT ON COLUMN region_audit_anchor.anchored_at IS '区域锚点写入 WORM 的时间';
COMMENT ON COLUMN region_audit_anchor.reported_at IS '中心接收并校验锚点的时间';
