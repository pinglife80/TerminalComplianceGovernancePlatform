package com.tcgp.controlplane.report;

import java.time.Instant;
import java.util.UUID;

/** 报表导出结果：带水印与 HMAC-SHA256 签名，导出行为本身写入控制面审计。 */
public record ReportExportResult(
        String exportId,
        UUID tenantId,
        UUID regionId,
        String approvalId,
        String purpose,
        String exportedBy,
        Instant exportedAt,
        String watermark,
        String signatureAlgorithm,
        String signature,
        ComplianceReportPage report) {}
