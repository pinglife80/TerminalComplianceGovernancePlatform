-- FR-AUD-03 区域审计查询结果/模糊过滤索引（决策/结果与动作/资源组合）。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE INDEX IF NOT EXISTS idx_audit_record_region_result
    ON audit_record (tenant_id, region_id, lower(result), occurred_at DESC);

CREATE INDEX IF NOT EXISTS idx_audit_record_region_actor
    ON audit_record (tenant_id, region_id, lower(actor), occurred_at DESC);

CREATE INDEX IF NOT EXISTS idx_audit_record_region_action
    ON audit_record (tenant_id, region_id, lower(action), occurred_at DESC);

CREATE INDEX IF NOT EXISTS idx_audit_record_region_resource
    ON audit_record (tenant_id, region_id, lower(resource), occurred_at DESC);
