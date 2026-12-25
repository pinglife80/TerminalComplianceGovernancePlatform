package com.tcgp.controlplane.audit;

import com.tcgp.controlplane.security.L3Redactor;
import com.tcgp.controlplane.security.Role;
import java.time.Instant;
import java.util.List;
import java.util.Set;
import java.util.UUID;

/**
 * 审计事件。授权失败等安全决策必须落审计，且独立于业务事务。
 * 前后快照为脱敏后的文本，不含 L3 明文；变更字段由快照自动推导或显式提供，会话标识为派生指纹。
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
        String sessionId,
        List<String> changedFields,
        Instant at) {

    public AuditEvent {
        roles = roles == null ? Set.of() : Set.copyOf(roles);
        resource = L3Redactor.redact(resource);
        beforeState = L3Redactor.redact(beforeState);
        afterState = L3Redactor.redact(afterState);
        reason = L3Redactor.redact(reason);
        userAgent = L3Redactor.redact(userAgent);
        String resolvedSession = sessionId == null || sessionId.isBlank()
                ? AuditRequestContext.currentSessionId()
                : sessionId;
        sessionId = resolvedSession == null || resolvedSession.isBlank()
                ? null
                : L3Redactor.redact(resolvedSession.trim());
        List<String> resolvedFields = changedFields == null
                ? AuditFieldChanges.derive(beforeState, afterState)
                : AuditFieldChanges.normalize(changedFields);
        changedFields = resolvedFields.stream().map(L3Redactor::redact).toList();
    }

    /** 兼容未携带会话/变更字段的调用点：会话来自请求审计上下文，变更字段由快照推导。 */
    public AuditEvent(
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
        this(
                tenantId,
                regionId,
                actor,
                roles,
                action,
                resource,
                beforeState,
                afterState,
                decision,
                reason,
                requestId,
                userAgent,
                null,
                null,
                at);
    }

    /**
     * 链域：区域固定为 {@code region:<id>}，无区域上下文时归入中心链。
     */
    public String chainScope() {
        return regionId == null ? "center" : "region:" + regionId;
    }
}
