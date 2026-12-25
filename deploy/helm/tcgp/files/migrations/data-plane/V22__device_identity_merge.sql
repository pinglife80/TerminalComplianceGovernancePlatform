-- 设备人工合并与拆分（FR-IDN-01、系统设计 §5.3/§6.2）：
-- 记录合并/拆分轨迹、可逆的设备快照（仅密文/HMAC，不含 L3 明文）与移动的身份历史/检测结果，
-- 合并后的来源设备摘要通过别名映射到目标设备，拆分可从快照恢复来源设备与归属数据。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

ALTER TABLE device
    ADD COLUMN merged_into uuid REFERENCES device (id),
    ADD COLUMN merged_at timestamptz;

CREATE TABLE device_merge_history (
    merge_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    target_device_id uuid NOT NULL REFERENCES device (id),
    source_device_id uuid NOT NULL,
    target_hash bytea NOT NULL,
    source_hash bytea NOT NULL,
    status varchar(16) NOT NULL CHECK (status IN ('MERGED', 'SPLIT')),
    reason varchar(512) NOT NULL DEFAULT '',
    source_snapshot jsonb NOT NULL,
    inherited_fields jsonb NOT NULL DEFAULT '[]'::jsonb,
    moved_history_ids jsonb NOT NULL DEFAULT '[]'::jsonb,
    moved_result_ids jsonb NOT NULL DEFAULT '[]'::jsonb,
    moved_history_count integer NOT NULL DEFAULT 0 CHECK (moved_history_count >= 0),
    moved_result_count integer NOT NULL DEFAULT 0 CHECK (moved_result_count >= 0),
    created_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    split_by varchar(128),
    split_reason varchar(512),
    split_at timestamptz,
    CONSTRAINT ck_device_merge_distinct CHECK (target_device_id <> source_device_id),
    CONSTRAINT ck_device_merge_hashes CHECK (
        octet_length(target_hash) = 32 AND octet_length(source_hash) = 32
    ),
    CONSTRAINT ck_device_merge_split CHECK (
        (status = 'MERGED' AND split_at IS NULL)
        OR (status = 'SPLIT' AND split_at IS NOT NULL AND split_by IS NOT NULL)
    )
);

CREATE UNIQUE INDEX uk_device_merge_active_source
    ON device_merge_history (tenant_id, region_id, source_device_id)
    WHERE status = 'MERGED';
CREATE INDEX idx_device_merge_target
    ON device_merge_history (tenant_id, region_id, target_device_id, created_at DESC);

ALTER TABLE device_merge_history ENABLE ROW LEVEL SECURITY;
ALTER TABLE device_merge_history FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_device_merge_history_tenant_region ON device_merge_history
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

CREATE INDEX idx_device_merged_into ON device (tenant_id, region_id, merged_into)
    WHERE merged_into IS NOT NULL;

COMMENT ON TABLE device_merge_history IS '设备人工合并/拆分轨迹与可逆快照（仅密文/HMAC，不含 L3 明文）';
COMMENT ON COLUMN device.merged_into IS '被人工合并到的目标设备 ID；拆分后清空';
COMMENT ON COLUMN device_merge_history.source_snapshot IS '合并前来源设备行快照（密文/HMAC 与元数据），用于拆分恢复';
COMMENT ON COLUMN device_merge_history.inherited_fields IS '合并时目标设备从来源继承的字段列表，拆分时按条件回退';
