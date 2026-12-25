-- 终端在线状态机与 IP 池（FR-IDN-04、系统设计 §5.3）：
-- 扩展 device 状态枚举以承载 ONLINE/STALE/OFFLINE/ARCHIVED 生命周期，
-- 新建 ip_pool 保存区域 IP 池配置（利用率由设备当前 IP 派生计算）。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

ALTER TABLE device DROP CONSTRAINT device_status_check;
ALTER TABLE device ADD CONSTRAINT device_status_check
    CHECK (status IN ('UNKNOWN', 'ACTIVE', 'INACTIVE', 'QUARANTINED', 'BLOCKED', 'STALE', 'ARCHIVED'));

CREATE TABLE ip_pool (
    pool_id varchar(64) PRIMARY KEY,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    name varchar(128) NOT NULL,
    cidr varchar(64) NOT NULL,
    vlan varchar(32) NOT NULL DEFAULT '',
    description varchar(256) NOT NULL DEFAULT '',
    created_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_by varchar(128) NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ck_ip_pool_name CHECK (length(btrim(name)) > 0),
    CONSTRAINT ck_ip_pool_cidr CHECK (cidr LIKE '%/%')
);

CREATE UNIQUE INDEX uk_ip_pool_cidr
    ON ip_pool (tenant_id, region_id, cidr);
CREATE UNIQUE INDEX uk_ip_pool_name
    ON ip_pool (tenant_id, region_id, lower(name));

ALTER TABLE ip_pool ENABLE ROW LEVEL SECURITY;
ALTER TABLE ip_pool FORCE ROW LEVEL SECURITY;
CREATE POLICY rls_ip_pool_tenant_region ON ip_pool
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

COMMENT ON TABLE ip_pool IS '区域 IP 地址池（IPv4 CIDR/VLAN），利用率按设备当前 IP 计算（FR-IDN-04）';
COMMENT ON COLUMN ip_pool.cidr IS 'IPv4 CIDR（规范化网络地址/前缀）';
