-- FR-AUD-03 审计查询结果/模糊过滤：为决策过滤与常用组合查询补充索引。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE INDEX IF NOT EXISTS idx_audit_record_scope_decision
    ON audit_record (tenant_id, chain_scope, lower(decision), occurred_at DESC);

CREATE INDEX IF NOT EXISTS idx_audit_record_scope_action
    ON audit_record (tenant_id, chain_scope, action, occurred_at DESC);

CREATE INDEX IF NOT EXISTS idx_audit_record_scope_resource
    ON audit_record (tenant_id, chain_scope, resource, occurred_at DESC);
