-- Task 4：执行恢复、执行 DLQ/告警与采集 DLQ。仅新增，不修改 V1-V7。

ALTER TABLE action
    ADD COLUMN attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    ADD COLUMN snapshot jsonb,
    ADD COLUMN snapshot_taken boolean NOT NULL DEFAULT false,
    ADD COLUMN execution_result jsonb,
    ADD COLUMN last_error text,
    ADD COLUMN next_attempt_at timestamptz,
    ADD COLUMN lease_owner varchar(128),
    ADD COLUMN lease_until timestamptz,
    ADD COLUMN requested_at timestamptz,
    ADD COLUMN trace_id varchar(64),
    ADD COLUMN attempt_started_at timestamptz,
    ADD COLUMN attempt_finished_at timestamptz;

CREATE INDEX idx_action_recovery
    ON action (tenant_id, region_id, next_attempt_at, lease_until, updated_at)
    WHERE state IN ('CREATED', 'DISPATCHING', 'VERIFYING', 'RETRYING', 'COMPENSATING');

CREATE TABLE action_dead_letter (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    action_id uuid NOT NULL,
    command_id varchar(128) NOT NULL,
    device_id_hash bytea NOT NULL,
    action_type varchar(32) NOT NULL,
    attempts integer NOT NULL CHECK (attempts >= 0),
    reason text NOT NULL,
    last_error text,
    failed_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT fk_action_dead_letter_action FOREIGN KEY (action_id) REFERENCES action (id),
    CONSTRAINT ck_action_dead_letter_device_hmac_len CHECK (octet_length(device_id_hash) = 32)
);

CREATE UNIQUE INDEX uk_action_dead_letter_command
    ON action_dead_letter (tenant_id, region_id, command_id);
CREATE INDEX idx_action_dead_letter_failed
    ON action_dead_letter (tenant_id, region_id, failed_at DESC);

CREATE TABLE action_alert (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    action_id uuid NOT NULL,
    command_id varchar(128) NOT NULL,
    device_id_hash bytea NOT NULL,
    kind varchar(32) NOT NULL CHECK (kind IN ('EXECUTION_FAILED', 'ROLLED_BACK', 'ROLLBACK_FAILED')),
    message text NOT NULL,
    alerted_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT fk_action_alert_action FOREIGN KEY (action_id) REFERENCES action (id),
    CONSTRAINT ck_action_alert_device_hmac_len CHECK (octet_length(device_id_hash) = 32)
);

CREATE UNIQUE INDEX uk_action_alert_command_kind
    ON action_alert (tenant_id, region_id, command_id, kind);
CREATE INDEX idx_action_alert_time
    ON action_alert (tenant_id, region_id, alerted_at DESC);

-- 原始样本是受控数据，仅可通过带租户/区域作用域和分页上限的服务查询。
CREATE TABLE ingest_dead_letter (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    event_id varchar(128) NOT NULL,
    source_id varchar(128) NOT NULL,
    source_type varchar(64) NOT NULL,
    protocol varchar(32) NOT NULL,
    reason text NOT NULL,
    raw_sample bytea NOT NULL,
    truncated boolean NOT NULL DEFAULT false,
    failed_at timestamptz NOT NULL,
    replay_state varchar(16) NOT NULL DEFAULT 'PENDING'
        CHECK (replay_state IN ('PENDING', 'REPLAYING', 'REPLAYED', 'FAILED')),
    replay_attempts integer NOT NULL DEFAULT 0 CHECK (replay_attempts >= 0),
    replay_owner varchar(128),
    replay_lease_until timestamptz,
    replayed_at timestamptz,
    last_replay_error text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX uk_ingest_dead_letter_event
    ON ingest_dead_letter (tenant_id, region_id, event_id);
CREATE INDEX idx_ingest_dead_letter_failed
    ON ingest_dead_letter (tenant_id, region_id, failed_at DESC);
CREATE INDEX idx_ingest_dead_letter_replay
    ON ingest_dead_letter (tenant_id, region_id, replay_state, replay_lease_until);

ALTER TABLE action FORCE ROW LEVEL SECURITY;
ALTER TABLE action_attempt FORCE ROW LEVEL SECURITY;
ALTER TABLE action_dead_letter ENABLE ROW LEVEL SECURITY;
ALTER TABLE action_dead_letter FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_action_dead_letter_tenant_region ON action_dead_letter
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

ALTER TABLE action_alert ENABLE ROW LEVEL SECURITY;
ALTER TABLE action_alert FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_action_alert_tenant_region ON action_alert
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

ALTER TABLE ingest_dead_letter ENABLE ROW LEVEL SECURITY;
ALTER TABLE ingest_dead_letter FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_ingest_dead_letter_tenant_region ON ingest_dead_letter
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

ALTER TABLE device FORCE ROW LEVEL SECURITY;
ALTER TABLE device_identity_history FORCE ROW LEVEL SECURITY;
ALTER TABLE event_record FORCE ROW LEVEL SECURITY;
ALTER TABLE compliance_result FORCE ROW LEVEL SECURITY;
ALTER TABLE audit_record FORCE ROW LEVEL SECURITY;
ALTER TABLE outbox FORCE ROW LEVEL SECURITY;
