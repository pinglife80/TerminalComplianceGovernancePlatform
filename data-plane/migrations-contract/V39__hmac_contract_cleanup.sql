-- 待发布 contract 迁移（见同目录 README.md；不要直接复制到 data-plane/migrations，直到应用版本已移除对过渡列的读写）。
-- 删除 V11 HMAC 盐轮换双写窗口新增的过渡列与相关索引。

DROP INDEX IF EXISTS idx_device_mac_hmac_previous;
DROP INDEX IF EXISTS idx_device_ip_hmac_previous;
DROP INDEX IF EXISTS idx_device_hostname_hmac_previous;
DROP INDEX IF EXISTS idx_compliance_result_device_hash_previous;
DROP INDEX IF EXISTS idx_action_device_hash_previous;

ALTER TABLE device
    DROP COLUMN IF EXISTS mac_hmac_previous,
    DROP COLUMN IF EXISTS ip_hmac_previous,
    DROP COLUMN IF EXISTS hostname_hmac_previous;

ALTER TABLE device_identity_history
    DROP COLUMN IF EXISTS value_hmac_previous;

ALTER TABLE event_record
    DROP COLUMN IF EXISTS device_id_hash_previous;

ALTER TABLE compliance_result
    DROP COLUMN IF EXISTS device_id_hash_previous;

ALTER TABLE action
    DROP COLUMN IF EXISTS device_id_hash_previous;
