-- G2-25 多副本幂等结果持久化（STD-BE-001 §9、系统设计 §6.2）：
-- 同一租户/区域/用户/方法/路径/幂等键在 24 小时内跨控制面副本与重启重放首次结果。
-- 仅保存响应摘要与响应体；不保存 L3 明文或密钥。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE IF NOT EXISTS api_idempotency (
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    user_id varchar(128) NOT NULL,
    method varchar(16) NOT NULL,
    path varchar(512) NOT NULL,
    idem_key varchar(128) NOT NULL,
    fingerprint varchar(64) NOT NULL,
    status integer NOT NULL CHECK (status >= 100 AND status <= 599),
    content_type varchar(128),
    body bytea NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, region_id, user_id, method, path, idem_key)
);

CREATE INDEX IF NOT EXISTS idx_api_idempotency_expires
    ON api_idempotency (expires_at);

ALTER TABLE api_idempotency ENABLE ROW LEVEL SECURITY;
ALTER TABLE api_idempotency FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_region_isolation ON api_idempotency
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid);

COMMENT ON TABLE api_idempotency IS
    '控制面写请求幂等结果（24h TTL，跨副本/重启重放，按租户/区域 RLS 隔离）';
