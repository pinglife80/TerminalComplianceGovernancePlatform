-- M2-04 #189/#201：处置动作审批、双人复核、生效窗口与自动到期。仅新增，不修改 V1-V8。

ALTER TABLE action
    ALTER COLUMN approved_by TYPE text,
    ADD COLUMN require_approval boolean NOT NULL DEFAULT false,
    ADD COLUMN approval_state varchar(16) NOT NULL DEFAULT 'NOT_REQUIRED',
    ADD COLUMN required_approvals smallint NOT NULL DEFAULT 1,
    ADD COLUMN approval_expires_at timestamptz,
    ADD COLUMN approval_requested_at timestamptz,
    ADD COLUMN approved_at timestamptz,
    ADD COLUMN approval_note varchar(500),
    ADD COLUMN effective_from timestamptz,
    ADD COLUMN effective_until timestamptz,
    ADD COLUMN expired_at timestamptz;

ALTER TABLE action
    ADD CONSTRAINT ck_action_approval_state
        CHECK (approval_state IN ('NOT_REQUIRED', 'PENDING', 'APPROVED', 'REJECTED', 'EXPIRED')),
    ADD CONSTRAINT ck_action_required_approvals
        CHECK (required_approvals IN (1, 2)),
    ADD CONSTRAINT ck_action_approval_consistency
        CHECK (
            (approval_state = 'NOT_REQUIRED' AND require_approval = false)
            OR (approval_state <> 'NOT_REQUIRED' AND require_approval = true)
        ),
    ADD CONSTRAINT ck_action_effective_window
        CHECK (effective_from IS NULL OR effective_until IS NULL OR effective_until > effective_from);

CREATE INDEX idx_action_approval_pending
    ON action (tenant_id, region_id, approval_expires_at)
    WHERE approval_state = 'PENDING';
CREATE INDEX idx_action_effective_expiry
    ON action (tenant_id, region_id, effective_until)
    WHERE state IN ('APPROVED', 'EFFECTIVE') AND effective_until IS NOT NULL;

COMMENT ON COLUMN action.require_approval IS '是否必须审批后才能执行；高风险动作默认 true';
COMMENT ON COLUMN action.approval_state IS '审批状态：NOT_REQUIRED/PENDING/APPROVED/REJECTED/EXPIRED';
COMMENT ON COLUMN action.required_approvals IS '完成审批所需的不同审批人数（双人复核=2，单人替代=1）';
COMMENT ON COLUMN action.approval_expires_at IS '待审批决策截止时间，逾期自动失效';
COMMENT ON COLUMN action.approved_by IS '完成审批的审批人标识（双人复核时为逗号分隔）';
COMMENT ON COLUMN action.effective_from IS '审批通过后的生效窗口起点';
COMMENT ON COLUMN action.effective_until IS '生效窗口终点，到期自动回滚且续期需重新审批';

CREATE TABLE action_approval (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    action_id uuid NOT NULL,
    approver varchar(128) NOT NULL,
    decision varchar(16) NOT NULL CHECK (decision IN ('APPROVED', 'REJECTED')),
    note varchar(500) NOT NULL,
    change_ticket varchar(128),
    single_operator boolean NOT NULL DEFAULT false,
    decided_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT fk_action_approval_action FOREIGN KEY (action_id) REFERENCES action (id),
    CONSTRAINT ck_action_approval_single_operator
        CHECK (NOT single_operator OR change_ticket IS NOT NULL)
);

CREATE UNIQUE INDEX uk_action_approval_approver
    ON action_approval (tenant_id, region_id, action_id, approver);
CREATE INDEX idx_action_approval_action
    ON action_approval (tenant_id, region_id, action_id, decided_at);

COMMENT ON TABLE action_approval IS '处置动作审批记录；同一动作同一审批人仅一条，双人复核要求不同审批人';
COMMENT ON COLUMN action_approval.change_ticket IS '单人项目替代双人复核时记录的变更单号';
COMMENT ON COLUMN action_approval.single_operator IS '是否以变更单+自动检查+事后审计替代双人复核';

ALTER TABLE action_approval ENABLE ROW LEVEL SECURITY;
ALTER TABLE action_approval FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_action_approval_tenant_region ON action_approval
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );
