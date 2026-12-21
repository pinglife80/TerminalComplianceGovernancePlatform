-- Task 3：控制面审计记录、独立链锚点与待补写事件；不包含 WORM 或冷热归档。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE audit_record (
    id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    region_id uuid,
    chain_scope varchar(72) NOT NULL,
    seq_no bigint NOT NULL CHECK (seq_no > 0),
    actor varchar(128),
    roles varchar(512) NOT NULL DEFAULT '',
    action varchar(128) NOT NULL,
    resource text NOT NULL,
    before_state text,
    after_state text,
    decision varchar(64),
    reason text,
    request_id varchar(128),
    user_agent text,
    occurred_at timestamptz NOT NULL,
    prev_hash varchar(64) NOT NULL CHECK (prev_hash ~ '^[0-9a-f]{64}$'),
    hash varchar(64) NOT NULL CHECK (hash ~ '^[0-9a-f]{64}$'),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uk_audit_record_chain_seq UNIQUE (tenant_id, chain_scope, seq_no)
);

CREATE INDEX idx_audit_record_tenant_time
    ON audit_record (tenant_id, chain_scope, occurred_at DESC, seq_no DESC);
CREATE INDEX idx_audit_record_resource
    ON audit_record (tenant_id, chain_scope, resource, occurred_at DESC);

CREATE TABLE audit_chain_anchor (
    tenant_id uuid NOT NULL,
    chain_scope varchar(72) NOT NULL,
    region_id uuid,
    head_seq_no bigint,
    head_hash varchar(64),
    expected_length bigint NOT NULL CHECK (expected_length >= 0),
    tail_seq_no bigint,
    tail_hash varchar(64),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, chain_scope),
    CONSTRAINT ck_audit_chain_anchor_hashes CHECK (
        (head_hash IS NULL OR head_hash ~ '^[0-9a-f]{64}$')
        AND (tail_hash IS NULL OR tail_hash ~ '^[0-9a-f]{64}$')
    ),
    CONSTRAINT ck_audit_chain_anchor_length CHECK (
        (expected_length = 0 AND head_seq_no IS NULL AND tail_seq_no IS NULL)
        OR (expected_length > 0 AND head_seq_no = 1 AND tail_seq_no = expected_length
            AND head_hash IS NOT NULL AND tail_hash IS NOT NULL)
    )
);

CREATE TABLE audit_pending_event (
    event_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    region_id uuid,
    chain_scope varchar(72) NOT NULL,
    actor varchar(128),
    roles varchar(512) NOT NULL DEFAULT '',
    action varchar(128) NOT NULL,
    resource text NOT NULL,
    before_state text,
    after_state text,
    decision varchar(64),
    reason text,
    request_id varchar(128),
    user_agent text,
    occurred_at timestamptz,
    status varchar(16) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING', 'DEAD_LETTER')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at timestamptz NOT NULL,
    lease_owner varchar(64),
    lease_until timestamptz,
    last_error varchar(128),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_audit_pending_event_due
    ON audit_pending_event (next_attempt_at, event_id)
    WHERE status = 'PENDING';

COMMENT ON TABLE audit_record IS 'L2 控制面审计哈希链；快照在入库前脱敏，不包含 L3 明文';
COMMENT ON COLUMN audit_record.id IS 'L1 审计事件不可变 ID，与待补写事件 ID 相同';
COMMENT ON COLUMN audit_record.tenant_id IS 'L2 租户标识，链键之一';
COMMENT ON COLUMN audit_record.region_id IS 'L2 区域标识，中心链可为空';
COMMENT ON COLUMN audit_record.chain_scope IS 'L1 链域：center 或 region:<id>，链键之一';
COMMENT ON COLUMN audit_record.seq_no IS 'L1 链内连续序号，从 1 开始';
COMMENT ON COLUMN audit_record.actor IS 'L2 脱敏操作者标识';
COMMENT ON COLUMN audit_record.roles IS 'L2 排序后的角色枚举';
COMMENT ON COLUMN audit_record.action IS 'L1 审计动作';
COMMENT ON COLUMN audit_record.resource IS 'L2 已脱敏资源标识';
COMMENT ON COLUMN audit_record.before_state IS 'L2 已脱敏变更前快照';
COMMENT ON COLUMN audit_record.after_state IS 'L2 已脱敏变更后快照';
COMMENT ON COLUMN audit_record.decision IS 'L1 安全或业务决策结果';
COMMENT ON COLUMN audit_record.reason IS 'L2 已脱敏原因与查询摘要';
COMMENT ON COLUMN audit_record.request_id IS 'L2 请求追踪标识';
COMMENT ON COLUMN audit_record.user_agent IS 'L2 已脱敏客户端标识';
COMMENT ON COLUMN audit_record.occurred_at IS 'L1 事件发生时间（UTC）';
COMMENT ON COLUMN audit_record.prev_hash IS 'L1 前序 SHA-256 小写十六进制';
COMMENT ON COLUMN audit_record.hash IS 'L1 SHA256(prev_hash + canonical(record))';
COMMENT ON COLUMN audit_record.created_at IS 'L1 入库时间（UTC）';

COMMENT ON TABLE audit_chain_anchor IS 'L1 独立持久化链头、链长与链尾锚点，用于发现记录删除';
COMMENT ON COLUMN audit_chain_anchor.tenant_id IS 'L2 租户标识，链键之一';
COMMENT ON COLUMN audit_chain_anchor.chain_scope IS 'L1 链域，链键之一';
COMMENT ON COLUMN audit_chain_anchor.region_id IS 'L2 区域标识，中心链可为空';
COMMENT ON COLUMN audit_chain_anchor.head_seq_no IS 'L1 独立锚定的首记录序号';
COMMENT ON COLUMN audit_chain_anchor.head_hash IS 'L1 独立锚定的首记录哈希';
COMMENT ON COLUMN audit_chain_anchor.expected_length IS 'L1 独立锚定的链长度';
COMMENT ON COLUMN audit_chain_anchor.tail_seq_no IS 'L1 独立锚定的尾记录序号';
COMMENT ON COLUMN audit_chain_anchor.tail_hash IS 'L1 独立锚定的尾记录哈希';
COMMENT ON COLUMN audit_chain_anchor.updated_at IS 'L1 锚点更新时间（UTC）';

COMMENT ON TABLE audit_pending_event IS 'L2 待补写审计事件；已脱敏，耗尽后保留为 DEAD_LETTER 并告警';
COMMENT ON COLUMN audit_pending_event.event_id IS 'L1 待写事件不可变 ID';
COMMENT ON COLUMN audit_pending_event.tenant_id IS 'L2 租户标识';
COMMENT ON COLUMN audit_pending_event.region_id IS 'L2 区域标识，中心链可为空';
COMMENT ON COLUMN audit_pending_event.chain_scope IS 'L1 目标链域';
COMMENT ON COLUMN audit_pending_event.actor IS 'L2 脱敏操作者标识';
COMMENT ON COLUMN audit_pending_event.roles IS 'L2 排序后的角色枚举';
COMMENT ON COLUMN audit_pending_event.action IS 'L1 审计动作';
COMMENT ON COLUMN audit_pending_event.resource IS 'L2 已脱敏资源标识';
COMMENT ON COLUMN audit_pending_event.before_state IS 'L2 已脱敏变更前快照';
COMMENT ON COLUMN audit_pending_event.after_state IS 'L2 已脱敏变更后快照';
COMMENT ON COLUMN audit_pending_event.decision IS 'L1 安全或业务决策结果';
COMMENT ON COLUMN audit_pending_event.reason IS 'L2 已脱敏原因与查询摘要';
COMMENT ON COLUMN audit_pending_event.request_id IS 'L2 请求追踪标识';
COMMENT ON COLUMN audit_pending_event.user_agent IS 'L2 已脱敏客户端标识';
COMMENT ON COLUMN audit_pending_event.occurred_at IS 'L1 原始事件发生时间（UTC），可为空';
COMMENT ON COLUMN audit_pending_event.status IS 'L1 PENDING 或重试耗尽的 DEAD_LETTER';
COMMENT ON COLUMN audit_pending_event.attempts IS 'L1 已执行补写次数';
COMMENT ON COLUMN audit_pending_event.next_attempt_at IS 'L1 有界退避后的下次执行时间';
COMMENT ON COLUMN audit_pending_event.lease_owner IS 'L2 多副本补写租约持有者';
COMMENT ON COLUMN audit_pending_event.lease_until IS 'L1 补写租约到期时间';
COMMENT ON COLUMN audit_pending_event.last_error IS 'L1 异常类型，不保存 SQL、快照或敏感错误内容';
COMMENT ON COLUMN audit_pending_event.created_at IS 'L1 创建时间（UTC）';
COMMENT ON COLUMN audit_pending_event.updated_at IS 'L1 更新时间（UTC）';
