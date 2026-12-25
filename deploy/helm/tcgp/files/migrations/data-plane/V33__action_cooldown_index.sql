-- V33: 加速同设备同规则动作冷却窗口查询（HasRecentAction），避免按规则维度扫描大量 action 记录。
CREATE INDEX idx_action_device_rule_time
    ON action (tenant_id, region_id, device_id_hash, rule_id, requested_at DESC);
