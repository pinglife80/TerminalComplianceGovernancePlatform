package com.tcgp.controlplane.slo;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.slo.SloExceptions.ReleaseFrozenException;
import com.tcgp.controlplane.slo.SloModels.ReleaseFreezeStatus;
import jakarta.servlet.http.HttpServletRequest;
import java.time.Instant;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.stereotype.Component;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.TransactionDefinition;
import org.springframework.transaction.support.TransactionTemplate;
import org.springframework.web.context.request.RequestContextHolder;
import org.springframework.web.context.request.ServletRequestAttributes;

/**
 * 发布冻结闸门（系统设计 §11.3/§12.4）：冻结期间阻止规则/配置/模型的非紧急发布；
 * 紧急发布需 {@code X-Emergency-Release: true}、ADMIN 角色与 {@code X-Change-Ticket} 变更单号，
 * 放行与拦截均写审计（不含 L3 明文）。
 */
@Component
public class ReleaseFreezeGuard {

    public static final String HEADER_EMERGENCY_RELEASE = "X-Emergency-Release";
    public static final String HEADER_CHANGE_TICKET = "X-Change-Ticket";

    private final SloService sloService;
    private final AuditSink auditSink;
    private final TransactionTemplate auditTransactions;

    public ReleaseFreezeGuard(
            SloService sloService,
            AuditSink auditSink,
            ObjectProvider<PlatformTransactionManager> transactionManagerProvider) {
        this.sloService = sloService;
        this.auditSink = auditSink;
        PlatformTransactionManager transactionManager = transactionManagerProvider.getIfAvailable();
        if (transactionManager == null) {
            this.auditTransactions = null;
        } else {
            TransactionTemplate template = new TransactionTemplate(transactionManager);
            template.setPropagationBehavior(TransactionDefinition.PROPAGATION_REQUIRES_NEW);
            this.auditTransactions = template;
        }
    }

    public void ensureReleaseAllowed(TenantContext context, String releaseType) {
        ReleaseFreezeStatus status = sloService.freezeStatus(context);
        if (status == null || !status.frozen()) {
            return;
        }
        HttpServletRequest request = currentRequest();
        boolean emergency = request != null
                && isTruthy(request.getHeader(HEADER_EMERGENCY_RELEASE));
        String ticket = request == null ? "" : trim(request.getHeader(HEADER_CHANGE_TICKET));
        boolean admin = context.roles().contains(Role.ADMIN);
        if (emergency && admin && !ticket.isEmpty() && ticket.length() <= 128) {
            audit(context, "release.freeze.override", releaseType, status, "ALLOW",
                    "changeTicket=" + ticket + ";source=" + status.source());
            return;
        }
        audit(context, "release.freeze.blocked", releaseType, status, "DENY",
                "RELEASE_FROZEN;source=" + status.source()
                        + ";triggerSlo=" + (status.triggerSlo() == null ? "" : status.triggerSlo()));
        throw new ReleaseFrozenException(releaseType, status.source(), status.triggerSlo());
    }

    private void audit(
            TenantContext context,
            String action,
            String releaseType,
            ReleaseFreezeStatus status,
            String decision,
            String reason) {
        if (auditSink == null) {
            return;
        }
        AuditEvent event = new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                "release:" + releaseType,
                "frozen=true;source=" + status.source() + ";version=" + status.version(),
                decision,
                decision,
                reason,
                context.requestId(),
                context.userAgent(),
                Instant.now());
        // 冻结拦截/紧急放行审计需独立于发布事务提交，避免 409 回滚导致审计丢失。
        if (auditTransactions != null) {
            auditTransactions.executeWithoutResult(txStatus -> auditSink.record(event));
        } else {
            auditSink.record(event);
        }
    }

    private static HttpServletRequest currentRequest() {
        if (RequestContextHolder.getRequestAttributes() instanceof ServletRequestAttributes attributes) {
            return attributes.getRequest();
        }
        return null;
    }

    private static boolean isTruthy(String raw) {
        String value = trim(raw).toLowerCase(java.util.Locale.ROOT);
        return "true".equals(value) || "1".equals(value) || "yes".equals(value);
    }

    private static String trim(String raw) {
        return raw == null ? "" : raw.trim();
    }
}
