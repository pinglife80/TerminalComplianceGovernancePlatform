-- IRREVERSIBLE 人工回滚脚本：V9__action_approval.sql
-- 风险：approved_by 由 varchar(128) 扩为 text，若存在长度 >128 的审批人记录，类型收窄会截断/失败，必须先备份并人工确认。
-- 执行顺序：确认无应用实例写入 -> 事务内锁超时 -> 校验长度 -> 收窄类型 -> 删除 V9 新增列/约束（仅在确认无需保留审批数据时）。
-- 默认不自动执行；执行前必须记录变更单、备份与影响范围。

BEGIN;
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

DO $$
DECLARE
    overflow_count bigint;
BEGIN
    SELECT count(*) INTO overflow_count FROM action WHERE length(approved_by) > 128;
    IF overflow_count > 0 THEN
        RAISE EXCEPTION 'IRREVERSIBLE: action.approved_by 存在 % 条超过 128 字符的记录，禁止自动收窄，请先人工处理', overflow_count;
    END IF;
END
$$;

ALTER TABLE action
    ALTER COLUMN approved_by TYPE varchar(128) USING approved_by::varchar(128);

-- 仅在确认不需要保留审批/生效窗口数据时执行以下删除：
-- ALTER TABLE action DROP CONSTRAINT IF EXISTS ck_action_approval_state;
-- ALTER TABLE action DROP CONSTRAINT IF EXISTS ck_action_required_approvals;
-- ALTER TABLE action DROP COLUMN IF EXISTS expired_at;
-- ALTER TABLE action DROP COLUMN IF EXISTS effective_until;
-- ALTER TABLE action DROP COLUMN IF EXISTS effective_from;
-- ALTER TABLE action DROP COLUMN IF EXISTS approval_note;
-- ALTER TABLE action DROP COLUMN IF EXISTS approved_at;
-- ALTER TABLE action DROP COLUMN IF EXISTS approval_requested_at;
-- ALTER TABLE action DROP COLUMN IF EXISTS approval_expires_at;
-- ALTER TABLE action DROP COLUMN IF EXISTS required_approvals;
-- ALTER TABLE action DROP COLUMN IF EXISTS approval_state;
-- ALTER TABLE action DROP COLUMN IF EXISTS require_approval;

COMMIT;
