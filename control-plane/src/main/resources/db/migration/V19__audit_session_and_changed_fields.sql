-- FR-AUD-01 操作审计补齐请求会话指纹与结构化变更字段：
-- 存量记录以 NULL/空串保持兼容，哈希链仅在新增字段非空时扩展规范序列化，历史记录哈希不失效。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

ALTER TABLE audit_record
    ADD COLUMN IF NOT EXISTS session_id varchar(128),
    ADD COLUMN IF NOT EXISTS changed_fields text NOT NULL DEFAULT '';

ALTER TABLE audit_pending_event
    ADD COLUMN IF NOT EXISTS session_id varchar(128),
    ADD COLUMN IF NOT EXISTS changed_fields text NOT NULL DEFAULT '';

COMMENT ON COLUMN audit_record.session_id IS 'FR-AUD-01 派生会话指纹（不落原始 Cookie 会话令牌）';
COMMENT ON COLUMN audit_record.changed_fields IS 'FR-AUD-01 结构化变更字段（逗号分隔，不含 L3 明文）';
COMMENT ON COLUMN audit_pending_event.session_id IS 'FR-AUD-01 待补写审计事件的派生会话指纹';
COMMENT ON COLUMN audit_pending_event.changed_fields IS 'FR-AUD-01 待补写审计事件的结构化变更字段';
