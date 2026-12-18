package com.tcgp.controlplane.audit;

import com.tcgp.controlplane.security.L3Redactor;
import com.tcgp.controlplane.security.Role;
import java.time.Instant;
import java.util.Set;
import java.util.UUID;

/**
 * 审计事件。授权失败等安全决策必须落审计，且独立于业务事务。
 * 前后快照为脱敏后的文本，不含 L3 明文。
 */
public record AuditEvent(
        UUID tenantId,
        UUID regionId,
        String actor,
        Set<Role> roles,
        String action,
        String resource,
        String beforeState,
        String afterState,
        String decision,
        String reason,
        String requestId,
        String userAgent,
        Instant at) {

    public AuditEvent {
        roles = roles == null ? Set.of() : Set.copyOf(roles);
        resource = L3Redactor.redact(resource);
        beforeState = L3Redactor.redact(beforeState);
        afterState = L3Redactor.redact(afterState);
        reason = L3Redactor.redact(reason);
        userAgent = L3Redactor.redact(userAgent);
    }

    /**
     * 链域：区域固定为 {@code region:<id>}，无区域上下文时归入中心链。
     */
    public String chainScope() {
        return regionId == null ? "center" : "region:" + regionId;
    }
}
