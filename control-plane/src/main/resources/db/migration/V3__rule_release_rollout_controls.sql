-- M3-03 灰度与定时下发：发布模式、灰度比例、生效窗口与 PAUSED 状态。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

ALTER TABLE rule_release
    ADD COLUMN IF NOT EXISTS rollout_mode varchar(32) NOT NULL DEFAULT 'FULL',
    ADD COLUMN IF NOT EXISTS canary_percent integer,
    ADD COLUMN IF NOT EXISTS effective_from timestamptz,
    ADD COLUMN IF NOT EXISTS effective_until timestamptz;

ALTER TABLE rule_release DROP CONSTRAINT IF EXISTS rule_release_status_check;
ALTER TABLE rule_release
    ADD CONSTRAINT ck_rule_release_status CHECK (status IN
        ('VALIDATED', 'DISTRIBUTING', 'ACKED', 'ACTIVE', 'PAUSED', 'FAILED', 'ROLLED_BACK'));

ALTER TABLE rule_release DROP CONSTRAINT IF EXISTS ck_rule_release_rollout_mode;
ALTER TABLE rule_release
    ADD CONSTRAINT ck_rule_release_rollout_mode CHECK (rollout_mode IN
        ('FULL', 'INCREMENTAL', 'CANARY', 'SCHEDULED'));

ALTER TABLE rule_release DROP CONSTRAINT IF EXISTS ck_rule_release_canary_percent;
ALTER TABLE rule_release
    ADD CONSTRAINT ck_rule_release_canary_percent CHECK (
        canary_percent IS NULL OR (canary_percent >= 1 AND canary_percent <= 100));

ALTER TABLE rule_release DROP CONSTRAINT IF EXISTS ck_rule_release_canary_scope;
ALTER TABLE rule_release
    ADD CONSTRAINT ck_rule_release_canary_scope CHECK (
        (canary_percent IS NULL OR rollout_mode IN ('CANARY', 'INCREMENTAL'))
        AND (rollout_mode NOT IN ('CANARY', 'INCREMENTAL') OR canary_percent IS NOT NULL));

ALTER TABLE rule_release DROP CONSTRAINT IF EXISTS ck_rule_release_effective_window;
ALTER TABLE rule_release
    ADD CONSTRAINT ck_rule_release_effective_window CHECK (
        effective_from IS NULL OR effective_until IS NULL OR effective_until > effective_from);

ALTER TABLE rule_release DROP CONSTRAINT IF EXISTS ck_rule_release_scheduled_window;
ALTER TABLE rule_release
    ADD CONSTRAINT ck_rule_release_scheduled_window CHECK (
        rollout_mode <> 'SCHEDULED' OR effective_from IS NOT NULL);

COMMENT ON COLUMN rule_release.rollout_mode IS 'M3-03 下发模式：FULL/INCREMENTAL/CANARY/SCHEDULED';
COMMENT ON COLUMN rule_release.canary_percent IS '灰度或增量下发比例 1-100，仅 CANARY/INCREMENTAL 适用';
COMMENT ON COLUMN rule_release.effective_from IS '定时下发生效窗口起点（RFC3339 UTC）';
COMMENT ON COLUMN rule_release.effective_until IS '生效窗口终点，必须晚于 effective_from';
