-- M3-07 审计到期删除审批与删除证明：归档到期受控删除、热数据过期前缀清理检查点与不可变删除证明索引。
-- 设计依据：系统设计 §5.9、§7.5、§8.6；FR-AUD-04；NFR-SEC-03；D5。
-- 数据域与 RLS：应用连接必须在事务内设置 tcgp.tenant_id 与 tcgp.region_id。
-- 回滚：仅允许在未产生删除证明时回滚本迁移；已产生删除证明须先归档证据并由变更单审批。

ALTER TABLE audit_archive_index
    ADD COLUMN deleted_at timestamptz,
    ADD COLUMN deletion_proof_id varchar(128);

CREATE INDEX idx_audit_archive_expired
    ON audit_archive_index (tenant_id, region_id, delete_after)
    WHERE deleted_at IS NULL;

COMMENT ON COLUMN audit_archive_index.deleted_at IS '归档对象按审批到期删除时间（UTC）；未删除为空';
COMMENT ON COLUMN audit_archive_index.deletion_proof_id IS '删除证明业务 ID，关联 audit_archive_deletion_proof';

CREATE TABLE audit_archive_deletion_proof (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    proof_id varchar(128) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    chain_scope varchar(72) NOT NULL,
    approval_id varchar(128) NOT NULL,
    purpose varchar(256) NOT NULL,
    actor varchar(128) NOT NULL,
    proof_object_key text NOT NULL,
    proof_checksum varchar(64) NOT NULL CHECK (proof_checksum ~ '^[0-9a-f]{64}$'),
    deleted_archive_count integer NOT NULL CHECK (deleted_archive_count >= 0),
    deleted_archives jsonb NOT NULL DEFAULT '[]'::jsonb,
    hot_from_seq bigint NOT NULL DEFAULT 0 CHECK (hot_from_seq >= 0),
    hot_to_seq bigint NOT NULL DEFAULT 0 CHECK (hot_to_seq >= 0),
    hot_deleted_count integer NOT NULL DEFAULT 0 CHECK (hot_deleted_count >= 0),
    hot_checkpoint_seq bigint NOT NULL DEFAULT 0 CHECK (hot_checkpoint_seq >= 0),
    hot_checkpoint_hash varchar(64) CHECK (
        hot_checkpoint_hash IS NULL OR hot_checkpoint_hash ~ '^[0-9a-f]{64}$'
    ),
    anchor_snapshots jsonb NOT NULL DEFAULT '[]'::jsonb,
    executed_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uk_audit_archive_deletion_proof UNIQUE (tenant_id, proof_id)
);

CREATE INDEX idx_audit_archive_deletion_proof_time
    ON audit_archive_deletion_proof (tenant_id, region_id, chain_scope, executed_at DESC);
CREATE INDEX idx_audit_archive_deletion_checkpoint
    ON audit_archive_deletion_proof (tenant_id, region_id, chain_scope, hot_checkpoint_seq DESC)
    WHERE hot_checkpoint_seq > 0;

COMMENT ON TABLE audit_archive_deletion_proof IS '审计到期删除证明索引；证明对象写入不可变 WORM 桶并关联审批单号/用途/操作人';
COMMENT ON COLUMN audit_archive_deletion_proof.approval_id IS '删除审批单号（必填）';
COMMENT ON COLUMN audit_archive_deletion_proof.purpose IS '删除用途/依据（必填，不得包含敏感明文）';
COMMENT ON COLUMN audit_archive_deletion_proof.deleted_archives IS '本次删除的归档条目哈希清单（与 WORM 删除证明对象一致）';
COMMENT ON COLUMN audit_archive_deletion_proof.hot_checkpoint_seq IS '热数据删除后的最后已删除序号检查点；热链校验从该序号后继续';
COMMENT ON COLUMN audit_archive_deletion_proof.hot_checkpoint_hash IS '已删除前缀末条记录哈希，用于热链断点续验';
COMMENT ON COLUMN audit_archive_deletion_proof.anchor_snapshots IS '因删除不再可从热链/归档重算的历史锚点根哈希快照列表';

ALTER TABLE audit_archive_deletion_proof ENABLE ROW LEVEL SECURITY;
CREATE POLICY rls_audit_archive_deletion_proof_tenant_region ON audit_archive_deletion_proof
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );
