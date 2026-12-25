-- 检测规则执行成本与超时观测（FR-DET-05、系统设计 §5.4/§6.3）：
-- 记录单条规则评估耗时（毫秒），供执行成本排序、超时保护与 SLO 统计使用。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

ALTER TABLE compliance_result
    ADD COLUMN cost_ms double precision CHECK (cost_ms IS NULL OR cost_ms >= 0);

COMMENT ON COLUMN compliance_result.cost_ms IS '单规则评估耗时（毫秒），用于成本排序与超时观测（FR-DET-05）';
