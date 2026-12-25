-- 节点治理（FR-GOV-04、系统设计 §5.11/§6.2/§8.1）：节点注册、心跳、健康、版本/容量上报与优雅下线。
-- 节点密钥仅存 SHA-256 哈希；一次性注册令牌绑定租户/区域并带过期时间，使用后不可复用。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE node_registration_token (
    token_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    token_hash char(64) NOT NULL UNIQUE,
    note varchar(256) NOT NULL DEFAULT '',
    created_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    used_at timestamptz,
    used_by_node_id varchar(128),
    CONSTRAINT ck_node_registration_token_hash CHECK (token_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT ck_node_registration_token_expiry CHECK (expires_at > created_at)
);

CREATE INDEX idx_node_registration_token_scope
    ON node_registration_token (tenant_id, region_id, expires_at);

CREATE TABLE node (
    tenant_id uuid NOT NULL,
    node_id varchar(128) NOT NULL,
    name varchar(128) NOT NULL DEFAULT '',
    role varchar(32) NOT NULL CHECK (
        role IN ('CONTROL_PLANE', 'GATEWAY', 'DATA_PLANE', 'INGEST', 'DETECTION', 'ENFORCEMENT')
    ),
    region_id uuid NOT NULL,
    agent_version varchar(64) NOT NULL DEFAULT '',
    status varchar(16) NOT NULL DEFAULT 'PENDING' CHECK (
        status IN ('PENDING', 'ONLINE', 'DRAINING', 'DRAINED', 'UPGRADING', 'REVOKED')
    ),
    token_hash char(64) NOT NULL UNIQUE,
    capacity jsonb NOT NULL DEFAULT '{}'::jsonb,
    target_version varchar(64),
    drain_reason varchar(500),
    drain_requested_by varchar(128),
    drain_requested_at timestamptz,
    upgrade_requested_by varchar(128),
    upgrade_requested_at timestamptz,
    registered_at timestamptz NOT NULL,
    last_heartbeat_at timestamptz,
    updated_at timestamptz NOT NULL,
    revision integer NOT NULL DEFAULT 1 CHECK (revision > 0),
    PRIMARY KEY (tenant_id, node_id),
    CONSTRAINT ck_node_token_hash CHECK (token_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT ck_node_id_format CHECK (node_id ~ '^[A-Za-z0-9_.:-]{1,128}$')
);

CREATE INDEX idx_node_scope ON node (tenant_id, region_id, status, node_id);

COMMENT ON TABLE node_registration_token IS '一次性节点注册令牌：绑定租户/区域、带过期时间，使用后记录 used_at/used_by_node_id';
COMMENT ON TABLE node IS '节点注册表：心跳、健康、软件版本/容量上报、优雅下线（drain）与升级目标';
COMMENT ON COLUMN node.token_hash IS '节点心跳密钥 SHA-256 哈希（明文仅在注册响应返回一次）';
COMMENT ON COLUMN node.status IS '生命周期状态：PENDING/ONLINE/DRAINING/DRAINED/UPGRADING/REVOKED；在线/离线健康由心跳时间派生';
