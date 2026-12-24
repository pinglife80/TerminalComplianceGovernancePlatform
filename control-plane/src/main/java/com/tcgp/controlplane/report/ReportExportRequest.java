package com.tcgp.controlplane.report;

import java.time.Instant;

/** 报表导出请求：要求审批编号与用途，并可限定时间窗口、时区与规则。 */
public record ReportExportRequest(
        String approvalId,
        String purpose,
        Instant from,
        Instant to,
        String timezone,
        String ruleId) {}
