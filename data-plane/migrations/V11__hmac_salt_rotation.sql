-- M2-02 HMAC 盐轮换双写窗口：仅新增过渡列，不修改既有列与索引。
-- 轮换窗口内主列写入新盐索引、*_previous 保留旧盐索引用于双读与重建校验；
-- 过渡列在后续 contract 发布中删除，不落任何盐值。

ALTER TABLE device
    ADD COLUMN mac_hmac_previous bytea,
    ADD COLUMN ip_hmac_previous bytea,
    ADD COLUMN hostname_hmac_previous bytea;
ALTER TABLE device
    ADD CONSTRAINT ck_device_mac_hmac_previous_len
        CHECK (mac_hmac_previous IS NULL OR octet_length(mac_hmac_previous) = 32),
    ADD CONSTRAINT ck_device_ip_hmac_previous_len
        CHECK (ip_hmac_previous IS NULL OR octet_length(ip_hmac_previous) = 32),
    ADD CONSTRAINT ck_device_hostname_hmac_previous_len
        CHECK (hostname_hmac_previous IS NULL OR octet_length(hostname_hmac_previous) = 32);
COMMENT ON COLUMN device.mac_hmac_previous IS 'HMAC 盐轮换双写窗口旧代 MAC 索引（32 字节），仅用于过渡查询与重建校验';
COMMENT ON COLUMN device.ip_hmac_previous IS 'HMAC 盐轮换双写窗口旧代 IP 索引（32 字节），仅用于过渡查询与重建校验';
COMMENT ON COLUMN device.hostname_hmac_previous IS 'HMAC 盐轮换双写窗口旧代主机名索引（32 字节），仅用于过渡查询与重建校验';

ALTER TABLE device_identity_history
    ADD COLUMN value_hmac_previous bytea;
ALTER TABLE device_identity_history
    ADD CONSTRAINT ck_device_identity_history_hmac_previous_len
        CHECK (value_hmac_previous IS NULL OR octet_length(value_hmac_previous) = 32);
COMMENT ON COLUMN device_identity_history.value_hmac_previous IS 'HMAC 盐轮换双写窗口旧代身份索引（32 字节），仅用于过渡查询与重建校验';

ALTER TABLE event_record
    ADD COLUMN device_id_hash_previous bytea;
ALTER TABLE event_record
    ADD CONSTRAINT ck_event_record_device_hmac_previous_len
        CHECK (device_id_hash_previous IS NULL OR octet_length(device_id_hash_previous) = 32);
COMMENT ON COLUMN event_record.device_id_hash_previous IS 'HMAC 盐轮换双写窗口旧代设备索引（32 字节）';

ALTER TABLE compliance_result
    ADD COLUMN device_id_hash_previous bytea;
ALTER TABLE compliance_result
    ADD CONSTRAINT ck_compliance_result_device_hmac_previous_len
        CHECK (device_id_hash_previous IS NULL OR octet_length(device_id_hash_previous) = 32);
COMMENT ON COLUMN compliance_result.device_id_hash_previous IS 'HMAC 盐轮换双写窗口旧代设备索引（32 字节）';

ALTER TABLE action
    ADD COLUMN device_id_hash_previous bytea;
ALTER TABLE action
    ADD CONSTRAINT ck_action_device_hmac_previous_len
        CHECK (device_id_hash_previous IS NULL OR octet_length(device_id_hash_previous) = 32);
COMMENT ON COLUMN action.device_id_hash_previous IS 'HMAC 盐轮换双写窗口旧代设备索引（32 字节），command_id 不因轮换变化';
