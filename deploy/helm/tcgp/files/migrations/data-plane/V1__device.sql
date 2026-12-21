-- 区域设备主数据与身份历史。
-- L3 字段只保存 AES-256-GCM 密文（*_cipher）与确定性 HMAC 索引（*_hmac），禁止明文落库。

CREATE TABLE device (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    mac_cipher bytea,
    mac_hmac bytea,
    ip_cipher bytea,
    ip_hmac bytea,
    hostname_cipher bytea,
    hostname_hmac bytea,
    vendor varchar(128),
    model varchar(128),
    os_type varchar(64),
    os_version varchar(64),
    device_type varchar(32),
    confidence numeric(5, 4) NOT NULL DEFAULT 0 CHECK (confidence >= 0 AND confidence <= 1),
    status varchar(32) NOT NULL DEFAULT 'UNKNOWN'
        CHECK (status IN ('UNKNOWN', 'ACTIVE', 'INACTIVE', 'QUARANTINED')),
    first_seen timestamptz,
    last_seen timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_by varchar(128) NOT NULL DEFAULT 'system',
    updated_by varchar(128) NOT NULL DEFAULT 'system',
    deleted_at timestamptz,
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    CONSTRAINT ck_device_mac_hmac_len CHECK (mac_hmac IS NULL OR octet_length(mac_hmac) = 32),
    CONSTRAINT ck_device_ip_hmac_len CHECK (ip_hmac IS NULL OR octet_length(ip_hmac) = 32),
    CONSTRAINT ck_device_hostname_hmac_len CHECK (hostname_hmac IS NULL OR octet_length(hostname_hmac) = 32)
);

CREATE UNIQUE INDEX uk_device_tenant_region_mac_hmac
    ON device (tenant_id, region_id, mac_hmac)
    WHERE mac_hmac IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX idx_device_tenant_region_status
    ON device (tenant_id, region_id, status, last_seen DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX idx_device_tenant_region_ip_hmac
    ON device (tenant_id, region_id, ip_hmac)
    WHERE ip_hmac IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX idx_device_tenant_region_hostname_hmac
    ON device (tenant_id, region_id, hostname_hmac)
    WHERE hostname_hmac IS NOT NULL AND deleted_at IS NULL;

COMMENT ON TABLE device IS '区域设备主数据；L3 字段仅存密文与 HMAC 索引，中心不复制明细';
COMMENT ON COLUMN device.tenant_id IS '租户隔离键，所有查询必须携带';
COMMENT ON COLUMN device.region_id IS '区域隔离键，所有查询必须携带';
COMMENT ON COLUMN device.mac_cipher IS 'L3：MAC 的 AES-256-GCM 密文';
COMMENT ON COLUMN device.mac_hmac IS 'L3 索引：MAC 的 HMAC-SHA256（32 字节），等值查询与唯一约束使用';
COMMENT ON COLUMN device.ip_cipher IS 'L3：IP 的 AES-256-GCM 密文';
COMMENT ON COLUMN device.ip_hmac IS 'L3 索引：IP 的 HMAC-SHA256（32 字节）';
COMMENT ON COLUMN device.hostname_cipher IS 'L3：主机名的 AES-256-GCM 密文';
COMMENT ON COLUMN device.hostname_hmac IS 'L3 索引：主机名的 HMAC-SHA256（32 字节）';
COMMENT ON COLUMN device.deleted_at IS '软删除时间；唯一约束只作用于未删除记录';

CREATE TABLE device_identity_history (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    device_id uuid NOT NULL,
    field varchar(32) NOT NULL CHECK (field IN ('mac', 'ip', 'hostname', 'account')),
    value_cipher bytea NOT NULL,
    value_hmac bytea NOT NULL,
    source varchar(64) NOT NULL,
    weight numeric(5, 4) NOT NULL DEFAULT 1 CHECK (weight >= 0 AND weight <= 1),
    observed_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by varchar(128) NOT NULL DEFAULT 'system',
    CONSTRAINT fk_device_identity_history_device FOREIGN KEY (device_id) REFERENCES device (id),
    CONSTRAINT ck_device_identity_history_hmac_len CHECK (octet_length(value_hmac) = 32)
);

CREATE UNIQUE INDEX uk_device_identity_history_observed
    ON device_identity_history (tenant_id, region_id, device_id, field, value_hmac, observed_at);
CREATE INDEX idx_device_identity_history_lookup
    ON device_identity_history (tenant_id, region_id, field, value_hmac);
CREATE INDEX idx_device_identity_history_device
    ON device_identity_history (tenant_id, region_id, device_id, observed_at DESC);

COMMENT ON TABLE device_identity_history IS '区域设备身份历史；明文只在内存解密用于匹配';
COMMENT ON COLUMN device_identity_history.value_cipher IS 'L3：身份值的 AES-256-GCM 密文';
COMMENT ON COLUMN device_identity_history.value_hmac IS 'L3 索引：身份值的 HMAC-SHA256（32 字节）';
