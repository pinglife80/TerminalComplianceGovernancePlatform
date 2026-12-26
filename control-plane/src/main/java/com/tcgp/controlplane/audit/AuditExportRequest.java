package com.tcgp.controlplane.audit;

import java.time.Instant;

/**
 * 审计导出请求：权限点 audit:export，必须提供审批编号与用途，导出行为本身写审计。
 */
public record AuditExportRequest(
        Instant from,
        Instant to,
        String actor,
        String action,
        String resource,
        String approvalId,
        String purpose,
        String decision,
        String keyword) {

    public AuditExportRequest(
            Instant from,
            Instant to,
            String actor,
            String action,
            String resource,
            String approvalId,
            String purpose) {
        this(from, to, actor, action, resource, approvalId, purpose, null, null);
    }
}
