-- V32: 加速区域审计链幂等去重查询（tenant_id + chain_scope + resource + action + actor），
-- 避免每条处置/审批审计写入在审计链上扫描历史记录导致数据库 CPU 饱和。
CREATE INDEX idx_audit_record_chain_resource_action
    ON audit_record (tenant_id, chain_scope, resource, action, actor);
