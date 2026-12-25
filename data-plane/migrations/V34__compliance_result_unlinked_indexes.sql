-- V34: 加速事件入库时回填未关联设备的检测结果（compliance_result.device_id IS NULL），
-- 避免每条事件对 compliance_result 全表顺序扫描（FR-IDN-01）。
CREATE INDEX idx_compliance_result_unlinked_device_hash
    ON compliance_result (tenant_id, region_id, device_id_hash)
    WHERE device_id IS NULL;
CREATE INDEX idx_compliance_result_unlinked_device_previous
    ON compliance_result (tenant_id, region_id, device_id_hash_previous)
    WHERE device_id IS NULL;
