-- G2-25 控制面幂等跨副本并发互斥（STD-BE-001 §9、系统设计 §6.2）：
-- 同一租户/区域/用户/方法/路径/幂等键的并发首次请求通过短租约 claim 互斥，
-- 租约过期后可被其他副本回收；结果仍保存于 api_idempotency，供等待副本轮询重放。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE IF NOT EXISTS api_idempotency_claim (
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    user_id varchar(128) NOT NULL,
    method varchar(16) NOT NULL,
    path varchar(512) NOT NULL,
    idem_key varchar(128) NOT NULL,
    fingerprint varchar(64) NOT NULL,
    lease_until timestamptz NOT NULL,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, region_id, user_id, method, path, idem_key)
);

CREATE INDEX IF NOT EXISTS idx_api_idempotency_claim_lease
    ON api_idempotency_claim (lease_until);

ALTER TABLE api_idempotency_claim ENABLE ROW LEVEL SECURITY;
ALTER TABLE api_idempotency_claim FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_region_isolation ON api_idempotency_claim
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
       AND region_id = NULLIF(current_setting('app.region_id', true), '')::uuid);

COMMENT ON TABLE api_idempotency_claim IS
    '控制面幂等请求短租约 claim（跨副本首次执行互斥，按租户/区域 RLS 隔离）';
