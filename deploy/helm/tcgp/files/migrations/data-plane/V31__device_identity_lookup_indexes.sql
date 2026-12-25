-- V31: 加速 HMAC 盐轮换双写列与设备身份匹配查询，避免每条事件对 device 全表扫描（FR-IDN-01/02）。
CREATE INDEX idx_device_tenant_region_mac_hmac_previous
    ON device (tenant_id, region_id, mac_hmac_previous);
CREATE INDEX idx_device_tenant_region_ip_hmac_previous
    ON device (tenant_id, region_id, ip_hmac_previous);
CREATE INDEX idx_device_tenant_region_hostname_hmac_previous
    ON device (tenant_id, region_id, hostname_hmac_previous);
CREATE INDEX idx_device_tenant_region_identity_active
    ON device (tenant_id, region_id, COALESCE(mac_hmac, hostname_hmac, ip_hmac));
CREATE INDEX idx_device_tenant_region_identity_previous
    ON device (tenant_id, region_id, COALESCE(mac_hmac_previous, hostname_hmac_previous, ip_hmac_previous));
