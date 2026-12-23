package com.tcgp.controlplane.security.breakglass;

import com.tcgp.controlplane.audit.AuditAlert;
import com.tcgp.controlplane.audit.AuditAlertSink;
import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Clock;
import java.time.Instant;
import java.util.Set;
import java.util.UUID;
import org.springframework.stereotype.Component;

/**
 * break-glass 强制审计与 P1 告警：激活申请/审批/吊销、登录与应急会话全部操作均写控制面审计链，
 * 并以 CRITICAL（P1）级别触发 {@link AuditAlertSink}；事件不包含口令或校验器。
 */
@Component
public class BreakGlassAuditLogger {

    public static final String ACTION_REQUEST = "auth.break-glass.request";
    public static final String ACTION_APPROVE = "auth.break-glass.approve";
    public static final String ACTION_REVOKE = "auth.break-glass.revoke";
    public static final String ACTION_EXPIRE = "auth.break-glass.expire";
    public static final String ACTION_LOGIN = "auth.break-glass.login";
    public static final String ACTION_ACCESS = "break-glass.access";

    private static final String SEVERITY_P1 = "CRITICAL";

    private final AuditSink auditSink;
    private final AuditAlertSink alertSink;
    private final Clock clock;

    public BreakGlassAuditLogger(AuditSink auditSink, AuditAlertSink alertSink, Clock clock) {
        this.auditSink = auditSink;
        this.alertSink = alertSink;
        this.clock = clock;
    }

    public void requested(TenantContext context, BreakGlassActivationView view) {
        record(
                view.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                ACTION_REQUEST,
                "break-glass-activation:" + view.activationId(),
                null,
                viewSummary(view),
                "ALLOW",
                "reason=" + safe(view.reason()) + ";changeTicket=" + safe(view.changeTicket()),
                context.requestId(),
                context.userAgent());
        raiseAlert(
                "BREAK_GLASS_REQUESTED",
                view.tenantId(),
                context.regionId(),
                "break-glass 激活申请 activation=" + view.activationId() + " requestedBy=" + context.userId());
    }

    public void requestedDenied(TenantContext context, String reason) {
        record(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                ACTION_REQUEST,
                "break-glass-activation",
                null,
                null,
                "DENY",
                reason,
                context.requestId(),
                context.userAgent());
        raiseAlert(
                "BREAK_GLASS_REQUEST_DENIED",
                context.tenantId(),
                context.regionId(),
                "break-glass 激活申请被拒绝 actor=" + context.userId() + " reason=" + reason);
    }

    public void approved(
            TenantContext context, BreakGlassActivationView view, String note, boolean activated) {
        record(
                view.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                ACTION_APPROVE,
                "break-glass-activation:" + view.activationId(),
                "approvals=" + (view.approvers().size() - 1),
                viewSummary(view),
                "ALLOW",
                "note=" + safe(note),
                context.requestId(),
                context.userAgent());
        raiseAlert(
                activated ? "BREAK_GLASS_ACTIVATED" : "BREAK_GLASS_APPROVED",
                view.tenantId(),
                context.regionId(),
                "break-glass 激活审批 activation=" + view.activationId()
                        + " approver=" + context.userId()
                        + " status=" + view.status()
                        + " expiresAt=" + view.expiresAt());
    }

    public void approveDenied(TenantContext context, String activationId, String reason) {
        record(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                ACTION_APPROVE,
                "break-glass-activation:" + safe(activationId),
                null,
                null,
                "DENY",
                reason,
                context.requestId(),
                context.userAgent());
        raiseAlert(
                "BREAK_GLASS_APPROVE_DENIED",
                context.tenantId(),
                context.regionId(),
                "break-glass 审批被拒绝 activation=" + safe(activationId)
                        + " actor=" + context.userId() + " reason=" + reason);
    }

    public void revokeDenied(TenantContext context, String activationId, String reason) {
        record(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                ACTION_REVOKE,
                "break-glass-activation:" + safe(activationId),
                null,
                null,
                "DENY",
                reason,
                context.requestId(),
                context.userAgent());
        raiseAlert(
                "BREAK_GLASS_REVOKE_DENIED",
                context.tenantId(),
                context.regionId(),
                "break-glass 吊销被拒绝 activation=" + safe(activationId)
                        + " actor=" + context.userId() + " reason=" + reason);
    }

    public void expired(UUID tenantId, UUID regionId, String activationId) {
        record(
                tenantId,
                regionId,
                "system",
                Set.of(),
                ACTION_EXPIRE,
                "break-glass-activation:" + safe(activationId),
                null,
                "status=EXPIRED",
                "ALLOW",
                "ttl_expired",
                null,
                null);
        raiseAlert(
                "BREAK_GLASS_EXPIRED",
                tenantId,
                regionId,
                "break-glass 激活窗口已过期 activation=" + safe(activationId));
    }

    public void revoked(TenantContext context, BreakGlassActivationView view, int revokedSessions) {
        record(
                view.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                ACTION_REVOKE,
                "break-glass-activation:" + view.activationId(),
                viewSummary(view),
                "status=REVOKED;revokedSessions=" + revokedSessions,
                "ALLOW",
                "reason=" + safe(view.revokeReason()),
                context.requestId(),
                context.userAgent());
        raiseAlert(
                "BREAK_GLASS_REVOKED",
                view.tenantId(),
                context.regionId(),
                "break-glass 已吊销 activation=" + view.activationId()
                        + " revokedBy=" + context.userId()
                        + " revokedSessions=" + revokedSessions);
    }

    public void loginAllowed(
            UUID tenantId,
            UUID regionId,
            String actor,
            String activationId,
            String requestId,
            String userAgent) {
        record(
                tenantId,
                regionId,
                actor,
                Set.of(Role.ADMIN),
                ACTION_LOGIN,
                "session",
                null,
                "activation=" + activationId + ";status=ACTIVE",
                "ALLOW",
                "break_glass_login",
                requestId,
                userAgent);
        raiseAlert(
                "BREAK_GLASS_LOGIN",
                tenantId,
                regionId,
                "break-glass 登录成功 actor=" + actor + " activation=" + activationId);
    }

    public void loginDenied(
            UUID tenantId,
            UUID regionId,
            String accountId,
            String reason,
            String requestId,
            String userAgent) {
        record(
                tenantId,
                regionId,
                "break-glass:" + safe(accountId),
                Set.of(),
                ACTION_LOGIN,
                "session",
                null,
                null,
                "DENY",
                reason,
                requestId,
                userAgent);
        raiseAlert(
                "BREAK_GLASS_LOGIN_DENIED",
                tenantId,
                regionId,
                "break-glass 登录被拒绝 account=" + safe(accountId) + " reason=" + reason);
    }

    public void accessAllowed(
            OidcSessionView session,
            String activationId,
            String method,
            String path,
            int status) {
        record(
                session.tenantId(),
                session.regionId(),
                session.actor(),
                Set.of(Role.ADMIN),
                ACTION_ACCESS,
                method + " " + path,
                null,
                "status=" + status + ";activation=" + activationId,
                "ALLOW",
                "break_glass_access",
                session.requestId(),
                session.userAgent());
        raiseAlert(
                "BREAK_GLASS_ACCESS",
                session.tenantId(),
                session.regionId(),
                "break-glass 操作 actor=" + session.actor()
                        + " method=" + method
                        + " path=" + path
                        + " status=" + status
                        + " activation=" + activationId);
    }

    public void accessDenied(
            UUID tenantId,
            UUID regionId,
            String actor,
            Set<Role> roles,
            String activationId,
            String method,
            String path,
            String reason,
            String requestId,
            String userAgent) {
        record(
                tenantId,
                regionId,
                actor,
                roles,
                ACTION_ACCESS,
                method + " " + path,
                null,
                null,
                "DENY",
                reason,
                requestId,
                userAgent);
        raiseAlert(
                "BREAK_GLASS_ACCESS_DENIED",
                tenantId,
                regionId,
                "break-glass 操作被拒绝 actor=" + actor
                        + " method=" + method
                        + " path=" + path
                        + " reason=" + reason
                        + " activation=" + activationId);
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
                clock.instant()));
    }

    private void raiseAlert(String code, UUID tenantId, UUID regionId, String message) {
        alertSink.raise(new AuditAlert(
                code,
                SEVERITY_P1,
                tenantId,
                regionId,
                regionId == null ? "center" : "region:" + regionId,
                message,
                clock.instant()));
    }

    private static String viewSummary(BreakGlassActivationView view) {
        return "activation=" + view.activationId()
                + ";status=" + view.status()
                + ";approvals=" + view.approvers().size()
                + ";required=" + view.requiredApprovers()
                + ";expiresAt=" + view.expiresAt();
    }

    private static String safe(String value) {
        if (value == null) {
            return "";
        }
        String trimmed = value.trim().replaceAll("[\\r\\n\\t]", " ");
        return trimmed.length() > 200 ? trimmed.substring(0, 200) : trimmed;
    }

    /** 审计访问上下文快照，避免审计器直接依赖会话对象。 */
    public record OidcSessionView(
            UUID tenantId,
            UUID regionId,
            String actor,
            String requestId,
            String userAgent) {
    }
}
