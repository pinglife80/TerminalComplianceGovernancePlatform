package com.tcgp.controlplane.report;

import com.tcgp.controlplane.bff.DataPlaneClient.ReportMetrics;
import java.time.Instant;
import java.util.UUID;

/**
 * 区域报表聚合快照（M3-08）：仅保存租户/区域级聚合指标，供同租户区域对比；
 * 不包含设备、IP、MAC、主机名或任何明细数据。
 */
public record RegionReportSnapshot(
        UUID tenantId,
        UUID regionId,
        String timezone,
        Instant from,
        Instant to,
        Instant generatedAt,
        Instant capturedAt,
        ReportMetrics summary) {}
