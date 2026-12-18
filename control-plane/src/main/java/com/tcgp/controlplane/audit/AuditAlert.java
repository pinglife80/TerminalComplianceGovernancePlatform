package com.tcgp.controlplane.audit;

import java.time.Instant;
import java.util.UUID;

/**
 * 审计告警：链校验失败或审计写入/重试失败时发出。
 */
public record AuditAlert(
        String code,
        String severity,
        UUID tenantId,
        UUID regionId,
        String chainScope,
        String message,
        Instant at) {
}
