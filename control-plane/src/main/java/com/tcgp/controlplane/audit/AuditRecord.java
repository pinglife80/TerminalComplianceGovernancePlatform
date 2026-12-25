package com.tcgp.controlplane.audit;

import com.tcgp.controlplane.security.Role;
import java.time.Instant;
import java.util.List;
import java.util.Set;
import java.util.UUID;

/**
 * 已固化到哈希链的审计记录，对应控制面 audit_record 表。
 * {@code prevHash} 与 {@code hash} 为 SHA-256 小写十六进制。
 */
public record AuditRecord(
        UUID id,
        UUID tenantId,
        UUID regionId,
        String chainScope,
        long seqNo,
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
        Instant at,
        String prevHash,
        String hash) {

    public AuditRecord {
        roles = roles == null ? Set.of() : Set.copyOf(roles);
        changedFields = AuditFieldChanges.normalize(changedFields);
    }

    /** 兼容历史/区域数据面记录：无会话与变更字段时哈希规范保持旧格式。 */
    public AuditRecord(
            UUID id,
            UUID tenantId,
            UUID regionId,
            String chainScope,
            long seqNo,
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
            Instant at,
            String prevHash,
            String hash) {
        this(
                id,
                tenantId,
                regionId,
                chainScope,
                seqNo,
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
                List.of(),
                at,
                prevHash,
                hash);
    }

    public AuditEvent toEvent() {
        return new AuditEvent(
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
                sessionId,
                changedFields,
                at);
    }
}
