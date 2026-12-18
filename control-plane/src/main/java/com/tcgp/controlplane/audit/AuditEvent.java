package com.tcgp.controlplane.audit;

import com.tcgp.controlplane.security.Role;
import java.time.Instant;
import java.util.Set;
import java.util.UUID;

/**
 * 审计事件。授权失败等安全决策必须落审计，且独立于业务事务。
 */
public record AuditEvent(
        UUID tenantId,
        UUID regionId,
        String actor,
        Set<Role> roles,
        String action,
        String resource,
        String decision,
        String reason,
        String requestId,
        String userAgent,
        Instant at) {

    public AuditEvent {
        roles = roles == null ? Set.of() : Set.copyOf(roles);
    }
}
