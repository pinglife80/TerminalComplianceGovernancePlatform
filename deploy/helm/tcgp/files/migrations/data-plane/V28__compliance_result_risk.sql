-- 风险累计（FR-DET-04、系统设计 §5.4）：记录累计风险分与单条结果的基础贡献。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

ALTER TABLE compliance_result
    ADD COLUMN risk_score double precision NOT NULL DEFAULT 0 CHECK (risk_score >= 0),
    ADD COLUMN risk_contribution double precision NOT NULL DEFAULT 0 CHECK (risk_contribution >= 0);

CREATE INDEX idx_compliance_result_risk_window
    ON compliance_result (tenant_id, region_id, device_id_hash, evaluated_at DESC)
    WHERE verdict = 'FAIL';

COMMENT ON COLUMN compliance_result.risk_score IS '评估窗口内累计风险分（风险权重 × 置信度累加，同规则去重）';
COMMENT ON COLUMN compliance_result.risk_contribution IS '单条结果基础风险贡献（风险权重 × 置信度），供窗口累计去重使用';
