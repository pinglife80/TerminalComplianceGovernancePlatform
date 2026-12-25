-- 机器身份 API Key（FR-GOV-03、系统设计 §5.11/§6.1/§8.2/§8.4）。
-- 仅保存不可逆 SHA-256 哈希与前缀，不保存明文密钥；按租户/区域绑定且限定角色 scope。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE api_key (
    api_key_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    name varchar(128) NOT NULL,
    key_prefix varchar(20) NOT NULL,
    key_hash varchar(64) NOT NULL,
    roles varchar(128) NOT NULL,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    revoked_by varchar(128),
    revoke_reason varchar(256),
    rotated_from uuid,
    created_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL,
    last_used_at timestamptz,
    CONSTRAINT uq_api_key_hash UNIQUE (key_hash),
    CONSTRAINT ck_api_key_hash CHECK (key_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT ck_api_key_roles CHECK (roles ~ '^[A-Z]+(,[A-Z]+)*$'),
    CONSTRAINT ck_api_key_expiry CHECK (expires_at > created_at),
    CONSTRAINT ck_api_key_revoke CHECK (
        (revoked_at IS NULL AND revoked_by IS NULL)
        OR (revoked_at IS NOT NULL AND revoked_by IS NOT NULL)
    )
);

CREATE INDEX idx_api_key_scope
    ON api_key (tenant_id, region_id, created_at DESC);
CREATE INDEX idx_api_key_expiry
    ON api_key (expires_at)
    WHERE revoked_at IS NULL;

COMMENT ON TABLE api_key IS '机器身份 API Key；哈希存储、可轮换、限定角色 scope 与租户/区域，不含明文密钥';
COMMENT ON COLUMN api_key.key_prefix IS '密钥展示前缀（不可反推完整密钥），仅用于识别与审计';
COMMENT ON COLUMN api_key.key_hash IS '完整密钥的 SHA-256 十六进制哈希；明文只在创建/轮换响应返回一次';
COMMENT ON COLUMN api_key.roles IS '逗号分隔的内置角色 scope（VIEWER/OPERATOR/AUDITOR/ADMIN）';
COMMENT ON COLUMN api_key.expires_at IS '强制轮换截止时间（默认签发后 180 天，过期即拒绝认证）';
COMMENT ON COLUMN api_key.rotated_from IS '轮换来源 API Key ID；旧密钥同时标记吊销';
