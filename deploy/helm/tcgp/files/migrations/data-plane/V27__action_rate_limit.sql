-- FR-ENF-01：统一动作模型补充 RATE_LIMIT（限速），扩展 action.action_type 约束。

ALTER TABLE action DROP CONSTRAINT IF EXISTS action_action_type_check;
ALTER TABLE action ADD CONSTRAINT action_action_type_check
    CHECK (action_type IN ('BLOCK', 'QUARANTINE', 'VLAN_MOVE', 'PORT_ISOLATE', 'RATE_LIMIT'));
