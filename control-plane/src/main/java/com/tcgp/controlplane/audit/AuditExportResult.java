package com.tcgp.controlplane.audit;

import java.time.Instant;
import java.util.List;
import java.util.UUID;

/** 审计导出结果：签名、水印、链域根哈希与导出记录。 */
public record AuditExportResult(
        String exportId,
        UUID tenantId,
        UUID regionId,
        List<ExportChainRoot> chainRoots,
        String watermark,
        String signatureAlgorithm,
        String signature,
        String approvalId,
        String purpose,
        String exportedBy,
        Instant exportedAt,
        List<ExportAuditRecord> records) {

    public AuditExportResult {
        chainRoots = chainRoots == null ? List.of() : List.copyOf(chainRoots);
        records = records == null ? List.of() : List.copyOf(records);
    }
}
