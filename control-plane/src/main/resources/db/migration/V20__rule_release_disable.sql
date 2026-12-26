-- FR-DET-02 规则显式停用：新增 DISABLED 发布状态与 DISABLE 幂等操作类型。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

ALTER TABLE rule_release DROP CONSTRAINT IF EXISTS ck_rule_release_status;
ALTER TABLE rule_release DROP CONSTRAINT IF EXISTS rule_release_status_check;
ALTER TABLE rule_release
    ADD CONSTRAINT ck_rule_release_status CHECK (status IN
        ('VALIDATED', 'DISTRIBUTING', 'ACKED', 'ACTIVE', 'PAUSED', 'FAILED', 'ROLLED_BACK', 'DISABLED'));

ALTER TABLE rule_write_idempotency DROP CONSTRAINT IF EXISTS rule_write_idempotency_operation_check;
ALTER TABLE rule_write_idempotency DROP CONSTRAINT IF EXISTS ck_rule_write_idempotency_operation;
ALTER TABLE rule_write_idempotency
    ADD CONSTRAINT ck_rule_write_idempotency_operation CHECK (operation IN
        ('PUBLISH', 'APPROVE', 'ACK', 'ROLLBACK', 'DISABLE'));

COMMENT ON COLUMN rule_release.status IS
    '规则发布状态：VALIDATED/DISTRIBUTING/ACKED/ACTIVE/PAUSED/FAILED/ROLLED_BACK/DISABLED';
