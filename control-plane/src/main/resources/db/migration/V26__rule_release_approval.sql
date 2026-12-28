-- Task 29 独立审批记录：记录规则发布审批决定、审批人与外部审批单号。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE IF NOT EXISTS rule_release_approval (
    id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    release_id uuid NOT NULL REFERENCES rule_release(id),
    rule_id varchar(128) NOT NULL,
    decision varchar(16) NOT NULL CHECK (decision IN ('APPROVED', 'REJECTED')),
    approver varchar(256) NOT NULL,
    approval_id varchar(256),
    comment varchar(500),
    decided_at timestamptz NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_rule_release_approval_release
    ON rule_release_approval (tenant_id, region_id, release_id, decided_at DESC);

ALTER TABLE rule_release_approval ENABLE ROW LEVEL SECURITY;
ALTER TABLE rule_release_approval FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_region_isolation ON rule_release_approval
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid);

COMMENT ON TABLE rule_release_approval IS 'Task 29 规则发布审批记录（决定、审批人、外部审批单号与意见）';
