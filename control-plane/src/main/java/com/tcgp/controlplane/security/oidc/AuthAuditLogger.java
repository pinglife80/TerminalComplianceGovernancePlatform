package com.tcgp.controlplane.security.oidc;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.security.Role;
import java.time.Instant;
import java.util.Set;
import java.util.UUID;
import org.springframework.stereotype.Component;

/**
 * 认证审计：登录成功/失败、登出、角色变更与越权/CSRF 拒绝写入控制面审计链。
 */
@Component
public class AuthAuditLogger {

    /** 未认证成功前尚无租户声明时使用的中心审计占位租户。 */
    public static final UUID SYSTEM_TENANT_ID = new UUID(0L, 0L);

    private final AuditSink auditSink;

    public AuthAuditLogger(AuditSink auditSink) {
        this.auditSink = auditSink;
    }

    public void loginAllowed(
            AuthenticatedIdentity identity,
            String requestId,
            String userAgent,
            String detail) {
        String after = "roles=" + sortedRoles(identity.roles()) + ";regions=" + identity.regionIds().size();
        for (UUID regionId : identity.regionIds()) {
            record(
                    identity.tenantId(),
                    regionId,
                    identity.userId(),
                    identity.roles(),
                    "auth.login",
                    "session",
                    null,
                    after,
                    "ALLOW",
                    detail,
                    requestId,
                    userAgent);
        }
    }

    public void loginDenied(
            UUID tenantId,
            UUID regionId,
            String actor,
            String reason,
            String requestId,
            String userAgent) {
        record(
                tenantId == null ? SYSTEM_TENANT_ID : tenantId,
                regionId,
                actor == null || actor.isBlank() ? "unknown" : actor,
                Set.of(),
                "auth.login",
                "session",
                null,
                null,
                "DENY",
                reason,
                requestId,
                userAgent);
    }

    public void logout(
            UUID tenantId,
            UUID regionId,
            String actor,
            Set<Role> roles,
            String requestId,
            String userAgent) {
        record(
                tenantId,
                regionId,
                actor,
                roles,
                "auth.logout",
                "session",
                null,
                "state=REVOKED",
                "ALLOW",
                "logout",
                requestId,
                userAgent);
    }

    public void denied(
            UUID tenantId,
            UUID regionId,
            String actor,
            Set<Role> roles,
            String action,
            String reason,
            String requestId,
            String userAgent) {
        record(
                tenantId == null ? SYSTEM_TENANT_ID : tenantId,
                regionId,
                actor == null || actor.isBlank() ? "unknown" : actor,
                roles,
                action,
                "auth",
                null,
                null,
                "DENY",
                reason,
                requestId,
                userAgent);
    }

    public void roleChanged(
            UUID tenantId,
            UUID regionId,
            String actor,
            Set<Role> roles,
            Set<Role> before,
            Set<Role> after,
            String requestId,
            String userAgent) {
        record(
                tenantId,
                regionId,
                actor,
                roles,
                "auth.role.change",
                "session",
                "roles=" + sortedRoles(before),
                "roles=" + sortedRoles(after),
                "ALLOW",
                "refresh",
                requestId,
                userAgent);
    }

    private void record(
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
            String userAgent) {
        auditSink.record(new AuditEvent(
                tenantId == null ? SYSTEM_TENANT_ID : tenantId,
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
                Instant.now()));
    }

    private static String sortedRoles(Set<Role> roles) {
        if (roles == null || roles.isEmpty()) {
            return "";
        }
        return roles.stream().map(Enum::name).sorted().reduce((a, b) -> a + "," + b).orElse("");
    }
}
