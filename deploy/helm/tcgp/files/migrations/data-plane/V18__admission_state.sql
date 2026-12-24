-- M3-06 准入联动模拟器状态持久化：会话、事件幂等结果、DHCP 租约/阻断状态与处置映射。
-- 设计依据：系统设计 §6.5、FR-ENF-06；准入联动在数据面重启后保持会话、隔离 VLAN 与
-- 恢复路径可回读，不因进程重启丢失准入状态（仅存 HMAC 设备摘要与会话/租约元数据，禁止 L3 明文）。
--
-- 行级安全：按 (tenant_id, region_id) 隔离，策略要求会话 tcgp.tenant_id/tcgp.region_id 匹配。
-- 回滚：删除 admission_state 表；回退前确认数据面已切换为纯内存会话模式。

CREATE TABLE admission_state (
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    state jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, region_id),
    CONSTRAINT ck_admission_state_object CHECK (jsonb_typeof(state) = 'object')
);

COMMENT ON TABLE admission_state IS '准入联动模拟器持久化状态（会话/事件幂等/DHCP 租约与阻断/处置映射，仅含 HMAC 与元数据）';
COMMENT ON COLUMN admission_state.state IS '准入状态快照 JSON；不含 MAC/IP/主机名等 L3 明文与 RADIUS 共享密钥';

ALTER TABLE admission_state ENABLE ROW LEVEL SECURITY;
CREATE POLICY rls_admission_state_tenant_region ON admission_state
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );
