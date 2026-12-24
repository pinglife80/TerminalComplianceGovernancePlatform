package com.tcgp.controlplane.report;

import com.tcgp.controlplane.bff.DataPlaneClient.ReportMetrics;
import com.tcgp.controlplane.bff.DataPlaneClient.RuleReport;
import java.time.Instant;
import java.util.List;
import java.util.Map;

/**
 * 控制面合规报表响应（M3-08）：汇总指标 + 分页后的规则维度聚合。
 * 所有字段均为聚合值，不包含设备/IP/MAC/主机名等明细。
 */
public record ComplianceReportPage(
        String tenantId,
        String regionId,
        Instant from,
        Instant to,
        String fromLocal,
        String toLocal,
        String timezone,
        Instant generatedAt,
        Map<String, String> metricDefinitions,
        ReportMetrics summary,
        List<RuleReport> byRule,
        int page,
        int pageSize,
        int total) {}
