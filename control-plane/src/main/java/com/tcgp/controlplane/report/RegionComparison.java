package com.tcgp.controlplane.report;

import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.UUID;

/**
 * 同租户区域对比报表响应（M3-08）：仅返回各区域聚合快照，
 * 非 ADMIN 角色仅返回当前会话区域，ADMIN 可查看同租户其他区域聚合快照，但不返回任何明细。
 */
public record RegionComparison(
        UUID tenantId,
        UUID currentRegionId,
        String scope,
        Instant generatedAt,
        Map<String, String> metricDefinitions,
        List<RegionReportSnapshot> regions) {}
