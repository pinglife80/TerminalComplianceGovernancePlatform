-- M3-08 报表：处置指令补充规则 ID 维度，用于按规则统计处置率/误报率并与检测结果口径一致。
-- 仅新增可空列并回填，不修改既有状态机与幂等约束。

ALTER TABLE action ADD COLUMN IF NOT EXISTS rule_id varchar(128);

-- 回填历史处置记录：按同设备、同规则版本最近的检测结果关联规则 ID。
UPDATE action a
SET rule_id = matched.rule_id
FROM (
    SELECT DISTINCT ON (tenant_id, region_id, device_id_hash, rule_version)
           tenant_id, region_id, device_id_hash, rule_version, rule_id
    FROM compliance_result
    ORDER BY tenant_id, region_id, device_id_hash, rule_version, evaluated_at DESC
) matched
WHERE a.rule_id IS NULL
  AND matched.tenant_id = a.tenant_id
  AND matched.region_id = a.region_id
  AND matched.device_id_hash = a.device_id_hash
  AND matched.rule_version = a.rule_version;

CREATE INDEX idx_action_rule_time
    ON action (tenant_id, region_id, rule_id, created_at DESC);

COMMENT ON COLUMN action.rule_id IS '触发该处置的规则 ID（报表规则维度聚合；历史数据按最近检测结果回填）';
