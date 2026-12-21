-- 区域 Outbox。业务写库与事件落盘在同一事务，异步投递后回填 published_at。

CREATE TABLE outbox (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    aggregate_type varchar(64) NOT NULL,
    aggregate_id varchar(128) NOT NULL,
    event_type varchar(128) NOT NULL,
    payload jsonb NOT NULL,
    headers jsonb NOT NULL DEFAULT '{}'::jsonb,
    idempotency_key varchar(256) NOT NULL,
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    last_error varchar(500),
    created_at timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz,
    created_by varchar(128) NOT NULL DEFAULT 'system',
    CONSTRAINT ck_outbox_payload_object CHECK (jsonb_typeof(payload) = 'object'),
    CONSTRAINT ck_outbox_headers_object CHECK (jsonb_typeof(headers) = 'object')
);

CREATE UNIQUE INDEX uk_outbox_idempotency
    ON outbox (tenant_id, region_id, idempotency_key);
CREATE INDEX idx_outbox_pending
    ON outbox (tenant_id, region_id, created_at)
    WHERE published_at IS NULL;
CREATE INDEX idx_outbox_published
    ON outbox (published_at)
    WHERE published_at IS NOT NULL;

COMMENT ON TABLE outbox IS '区域事件发件箱；与业务写库同事务，禁止写库后直接发 Kafka';
COMMENT ON COLUMN outbox.payload IS '事件载荷；禁止包含 L3 明文';
COMMENT ON COLUMN outbox.idempotency_key IS '事件幂等键，按租户+区域唯一';
COMMENT ON COLUMN outbox.last_error IS '最近一次投递失败摘要，禁止包含凭证';
