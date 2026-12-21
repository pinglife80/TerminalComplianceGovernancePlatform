-- 区域事件元数据。原始报文只存对象存储引用与哈希，不进入主表。

CREATE TABLE event_record (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id varchar(128) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    event_type varchar(64) NOT NULL,
    source_id varchar(128) NOT NULL,
    device_id_hash bytea,
    event_time timestamptz NOT NULL,
    ingest_time timestamptz NOT NULL DEFAULT now(),
    quality_score numeric(5, 4) NOT NULL DEFAULT 0 CHECK (quality_score >= 0 AND quality_score <= 1),
    payload_ref text NOT NULL,
    payload_hash bytea NOT NULL,
    idempotency_key varchar(256) NOT NULL,
    trace_id varchar(64),
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by varchar(128) NOT NULL DEFAULT 'system',
    CONSTRAINT ck_event_record_device_hmac_len CHECK (device_id_hash IS NULL OR octet_length(device_id_hash) = 32),
    CONSTRAINT ck_event_record_payload_hash_len CHECK (octet_length(payload_hash) = 32)
);

CREATE UNIQUE INDEX uk_event_record_event
    ON event_record (tenant_id, region_id, event_id);
CREATE UNIQUE INDEX uk_event_record_idempotency
    ON event_record (tenant_id, region_id, idempotency_key);
CREATE INDEX idx_event_record_type_time
    ON event_record (tenant_id, region_id, event_type, event_time DESC);
CREATE INDEX idx_event_record_device_time
    ON event_record (tenant_id, region_id, device_id_hash, event_time DESC)
    WHERE device_id_hash IS NOT NULL;

COMMENT ON TABLE event_record IS '区域事件元数据；原始报文存对象存储，主表只保留引用与哈希';
COMMENT ON COLUMN event_record.event_id IS '事件唯一 ID，消费端按此幂等';
COMMENT ON COLUMN event_record.device_id_hash IS '设备 HMAC-SHA256（32 字节），禁止明文 MAC/IP';
COMMENT ON COLUMN event_record.payload_ref IS '对象存储引用；禁止在库内保存原始报文';
COMMENT ON COLUMN event_record.payload_hash IS '原始报文 SHA-256（32 字节）';
COMMENT ON COLUMN event_record.idempotency_key IS '生产方幂等键，按租户+区域唯一';
