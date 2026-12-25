package com.tcgp.controlplane.audit;

import java.time.Instant;
import java.util.List;

/** 导出的单条审计记录，带水印且不包含 L3 明文。 */
public record ExportAuditRecord(
        String id,
        String chainScope,
        long seqNo,
        String actor,
        String action,
        String resource,
        String beforeState,
        String afterState,
        String decision,
        String reason,
        String requestId,
        String userAgent,
        String sessionId,
        List<String> changedFields,
        Instant at,
        String prevHash,
        String hash,
        String watermark) {

    public ExportAuditRecord {
        changedFields = AuditFieldChanges.normalize(changedFields);
    }
}
