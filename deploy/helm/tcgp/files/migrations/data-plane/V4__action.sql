-- 区域处置指令与执行尝试。command_id 与 idempotency_key 由唯一约束保证幂等。

CREATE TABLE action (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    action_id varchar(128) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    device_id_hash bytea NOT NULL,
    action_type varchar(32) NOT NULL
        CHECK (action_type IN ('BLOCK', 'QUARANTINE', 'VLAN_MOVE', 'PORT_ISOLATE')),
    target varchar(256),
    state varchar(32) NOT NULL DEFAULT 'CREATED'
        CHECK (state IN (
            'CREATED', 'VALIDATING', 'INVALID', 'APPROVED', 'REJECTED', 'DISPATCHING',
            'VERIFYING', 'EFFECTIVE', 'RETRYING', 'COMPENSATING', 'ROLLED_BACK', 'FAILED'
        )),
    rule_version varchar(64) NOT NULL,
    command_id varchar(128) NOT NULL,
    idempotency_key varchar(256) NOT NULL,
    requested_by varchar(128) NOT NULL,
    approved_by varchar(128),
    reason varchar(500),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_by varchar(128) NOT NULL DEFAULT 'system',
    updated_by varchar(128) NOT NULL DEFAULT 'system',
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    CONSTRAINT ck_action_device_hmac_len CHECK (octet_length(device_id_hash) = 32)
);

CREATE UNIQUE INDEX uk_action_action
    ON action (tenant_id, region_id, action_id);
CREATE UNIQUE INDEX uk_action_command
    ON action (tenant_id, region_id, command_id);
CREATE UNIQUE INDEX uk_action_idempotency
    ON action (tenant_id, region_id, idempotency_key);
CREATE INDEX idx_action_device_time
    ON action (tenant_id, region_id, device_id_hash, created_at DESC);
CREATE INDEX idx_action_state_time
    ON action (tenant_id, region_id, state, updated_at DESC);

COMMENT ON TABLE action IS '区域处置指令；同设备串行，command_id 幂等';
COMMENT ON COLUMN action.device_id_hash IS '设备 HMAC-SHA256（32 字节），禁止明文 MAC/IP';
COMMENT ON COLUMN action.command_id IS 'hash(device_id_hash + action_type + target + rule_version)';
COMMENT ON COLUMN action.idempotency_key IS '调用方幂等键，24 小时内同键返回首次结果';
COMMENT ON COLUMN action.state IS 'Action Saga 状态机，见设计文档 5.7';

CREATE TABLE action_attempt (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    action_id uuid NOT NULL,
    attempt_no integer NOT NULL CHECK (attempt_no > 0),
    result varchar(32) NOT NULL CHECK (result IN ('SUCCESS', 'FAILED', 'RETRYING', 'ROLLED_BACK')),
    error_code varchar(64),
    error_message varchar(500),
    started_at timestamptz NOT NULL,
    finished_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT fk_action_attempt_action FOREIGN KEY (action_id) REFERENCES action (id)
);

CREATE UNIQUE INDEX uk_action_attempt_no
    ON action_attempt (tenant_id, region_id, action_id, attempt_no);
CREATE INDEX idx_action_attempt_action
    ON action_attempt (tenant_id, region_id, action_id, started_at DESC);

COMMENT ON TABLE action_attempt IS '处置指令逐次执行记录，用于重试、回读与补偿审计';
COMMENT ON COLUMN action_attempt.error_message IS '脱敏错误摘要，禁止包含凭证与内部地址';
