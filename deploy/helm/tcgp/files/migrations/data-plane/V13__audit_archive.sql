-- M3-07 审计归档：热数据 180 天 + WORM 归档默认 3 年（可配 1/3 年），
-- 每日根哈希锚点与归档索引。设计依据：系统设计 §5.9、§7.5、§8.6；FR-AUD-04；NFR-SEC-03；D5。
--
-- 数据域与 RLS：应用连接必须在事务内设置 tcgp.tenant_id 与 tcgp.region_id；
-- 迁移账号为表 owner 默认绕过 RLS，生产应用账号不得使用 owner；未设置会话变量时策略默认拒绝。
-- 归档对象本体写入不可变 WORM 存储（开发态为文件系统替身），数据库只保存索引、校验和与到期时间。
-- 回滚：按 audit_archive_anchor -> audit_archive_index 顺序删除；
-- 删除前须确认 WORM 归档对象仍可校验且到期删除已按审批流程记录删除证明。

CREATE TABLE audit_archive_index (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    archive_id varchar(128) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    chain_scope varchar(72) NOT NULL,
    archive_date date NOT NULL,
    from_seq bigint NOT NULL CHECK (from_seq > 0),
    to_seq bigint NOT NULL CHECK (to_seq >= from_seq),
    record_count integer NOT NULL CHECK (record_count > 0),
    prev_hash varchar(64) NOT NULL CHECK (prev_hash ~ '^[0-9a-f]{64}$'),
    root_hash varchar(64) NOT NULL CHECK (root_hash ~ '^[0-9a-f]{64}$'),
    object_key text NOT NULL,
    object_checksum varchar(64) NOT NULL CHECK (object_checksum ~ '^[0-9a-f]{64}$'),
    object_size bigint NOT NULL CHECK (object_size > 0),
    format varchar(16) NOT NULL DEFAULT 'CSV_GZ' CHECK (format IN ('CSV_GZ')),
    hot_retention_days integer NOT NULL CHECK (hot_retention_days > 0),
    retention_years integer NOT NULL CHECK (retention_years IN (1, 3)),
    delete_after timestamptz NOT NULL,
    watermark varchar(256) NOT NULL,
    archived_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uk_audit_archive_id UNIQUE (tenant_id, archive_id),
    CONSTRAINT uk_audit_archive_range UNIQUE (tenant_id, chain_scope, from_seq, to_seq)
);

CREATE INDEX idx_audit_archive_date
    ON audit_archive_index (tenant_id, region_id, chain_scope, archive_date DESC);
CREATE INDEX idx_audit_archive_delete_after
    ON audit_archive_index (tenant_id, region_id, delete_after);

COMMENT ON TABLE audit_archive_index IS '审计冷归档索引；归档文件写入 WORM 存储，索引回写对象键、校验和与到期时间';
COMMENT ON COLUMN audit_archive_index.archive_id IS '归档清单业务 ID，租户内唯一';
COMMENT ON COLUMN audit_archive_index.archive_date IS '归档执行日期（UTC）';
COMMENT ON COLUMN audit_archive_index.from_seq IS '归档覆盖的最小链序号';
COMMENT ON COLUMN audit_archive_index.to_seq IS '归档覆盖的最大链序号';
COMMENT ON COLUMN audit_archive_index.prev_hash IS '归档首条记录前序哈希，用于衔接热链';
COMMENT ON COLUMN audit_archive_index.root_hash IS '归档末条记录哈希，作为该归档根哈希';
COMMENT ON COLUMN audit_archive_index.object_checksum IS '归档对象 SHA-256 校验和（64 位小写十六进制）';
COMMENT ON COLUMN audit_archive_index.hot_retention_days IS '策略生效时的在线热数据保留天数（默认 180）';
COMMENT ON COLUMN audit_archive_index.retention_years IS 'WORM 归档保留年限（默认 3，可配 1 或 3）';
COMMENT ON COLUMN audit_archive_index.delete_after IS '归档到期可申请删除时间；到期删除需审批并留删除证明';
COMMENT ON COLUMN audit_archive_index.watermark IS '归档文件水印，用于泄露溯源';

CREATE TABLE audit_archive_anchor (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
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
    reported_to_center boolean NOT NULL DEFAULT false,
    reported_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uk_audit_archive_anchor UNIQUE (tenant_id, chain_scope, anchor_date)
);

CREATE INDEX idx_audit_archive_anchor_date
    ON audit_archive_anchor (tenant_id, region_id, chain_scope, anchor_date);

COMMENT ON TABLE audit_archive_anchor IS '每日审计链根哈希锚点；对象锚定 WORM 并上报中心校验链连续性';
COMMENT ON COLUMN audit_archive_anchor.anchor_date IS '锚定日期（UTC，YYYY-MM-DD）';
COMMENT ON COLUMN audit_archive_anchor.chain_length IS '锚定时区域内审计链长度（序号总数）';
COMMENT ON COLUMN audit_archive_anchor.root_hash IS '锚定时链尾记录哈希；空链为全零哈希';
COMMENT ON COLUMN audit_archive_anchor.previous_anchor_date IS '前一锚定日期，用于跨日连续性校验';
COMMENT ON COLUMN audit_archive_anchor.previous_root_hash IS '前一锚点根哈希，用于跨日连续性校验';
COMMENT ON COLUMN audit_archive_anchor.reported_to_center IS '是否已上报控制面完成跨链连续性校验';

ALTER TABLE audit_archive_index ENABLE ROW LEVEL SECURITY;
CREATE POLICY rls_audit_archive_index_tenant_region ON audit_archive_index
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

ALTER TABLE audit_archive_anchor ENABLE ROW LEVEL SECURITY;
CREATE POLICY rls_audit_archive_anchor_tenant_region ON audit_archive_anchor
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );
