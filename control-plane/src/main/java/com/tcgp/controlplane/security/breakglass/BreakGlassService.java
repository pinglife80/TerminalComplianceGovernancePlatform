package com.tcgp.controlplane.security.breakglass;

import com.tcgp.controlplane.audit.AuditRequestContext;
import com.tcgp.controlplane.security.AccessDeniedException;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.security.breakglass.BreakGlassAuditLogger.OidcSessionView;
import com.tcgp.controlplane.security.oidc.AuthenticatedIdentity;
import com.tcgp.controlplane.security.oidc.OidcSession;
import com.tcgp.controlplane.security.oidc.OidcSessionService;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.MessageDigest;
import java.time.Clock;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import javax.crypto.SecretKeyFactory;
import javax.crypto.spec.PBEKeySpec;
import org.slf4j.MDC;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;

/**
 * break-glass 应急账号状态机：单账号、双人审批（请求人不可自批）、24 小时窗口、吊销与强制审计。
 *
 * <p>激活与应急会话状态与本地 OIDC 会话保持一致的技术准备边界（进程内存储）；多副本共享状态与
 * 离线审批流程归 M4-08。凭证只从外部 Secret/KMS/Vault 挂载的校验器读取，不保存明文。
 */
@Service
public class BreakGlassService {

    public static final String STATUS_PENDING = "PENDING_APPROVAL";
    public static final String STATUS_ACTIVE = "ACTIVE";
    public static final String STATUS_REVOKED = "REVOKED";
    public static final String STATUS_EXPIRED = "EXPIRED";

    private static final String ALERT_EXPIRED = "BREAK_GLASS_EXPIRED";

    private final BreakGlassProperties properties;
    private final BreakGlassCredentialProvider credentialProvider;
    private final OidcSessionService sessionService;
    private final BreakGlassAuditLogger auditLogger;
    private final Clock clock;

    private final Object lock = new Object();
    private final Map<String, Activation> activations = new LinkedHashMap<>();
    private final Map<String, String> sessionActivations = new ConcurrentHashMap<>();
    private String currentActivationId;

    public BreakGlassService(
            BreakGlassProperties properties,
            BreakGlassCredentialProvider credentialProvider,
            OidcSessionService sessionService,
            BreakGlassAuditLogger auditLogger,
            Clock clock) {
        this.properties = properties;
        this.credentialProvider = credentialProvider;
        this.sessionService = sessionService;
        this.auditLogger = auditLogger;
        this.clock = clock;
    }

    public boolean isEnabled() {
        return properties.isEnabled();
    }

    public String accountId() {
        return properties.normalizedAccountId();
    }

    public BreakGlassActivationView request(
            TenantContext context, String reason, String changeTicket) {
        requireEnabled();
        requireConfiguredScope(context);
        String normalizedReason = validateReason(reason);
        String normalizedTicket = normalizeChangeTicket(changeTicket);
        synchronized (lock) {
            Instant now = clock.instant();
            Activation open = currentPendingOrActive(now);
            if (open != null) {
                auditLogger.requestedDenied(context, "activation_already_open");
                throw BreakGlassException.conflict("activation_already_open");
            }
            String activationId = "bg-" + UUID.randomUUID().toString().replace("-", "");
            Activation activation = new Activation(
                    activationId,
                    properties.getTenantId(),
                    List.copyOf(properties.getRegionIds()),
                    context.userId(),
                    normalizedReason,
                    normalizedTicket,
                    now,
                    now.plus(properties.getApprovalTtl()),
                    Map.of(),
                    STATUS_PENDING,
                    null,
                    null,
                    null,
                    null,
                    null);
            activations.put(activationId, activation);
            currentActivationId = activationId;
            BreakGlassActivationView view = toView(activation);
            auditLogger.requested(context, view);
            return view;
        }
    }

    public BreakGlassActivationView approve(
            TenantContext context, String activationId, String note) {
        requireEnabled();
        requireConfiguredScope(context);
        String normalizedId = normalizeActivationId(activationId);
        String normalizedNote = normalizeNote(note);
        synchronized (lock) {
            Instant now = clock.instant();
            Activation activation = activations.get(normalizedId);
            if (activation == null) {
                auditLogger.approveDenied(context, normalizedId, "activation_not_found");
                throw BreakGlassException.notFound();
            }
            activation = refresh(activation, now);
            if (!STATUS_PENDING.equals(activation.status())) {
                auditLogger.approveDenied(context, normalizedId, "status_" + activation.status().toLowerCase());
                throw BreakGlassException.conflict("activation_not_pending");
            }
            if (context.userId().equals(activation.requestedBy())) {
                auditLogger.approveDenied(context, normalizedId, "self_approval_not_allowed");
                throw BreakGlassException.forbidden("self_approval_not_allowed");
            }
            if (activation.approvals().containsKey(context.userId())) {
                return toView(activation);
            }
            Map<String, Instant> approvals = new LinkedHashMap<>(activation.approvals());
            approvals.put(context.userId(), now);
            boolean activated = approvals.size() >= BreakGlassProperties.REQUIRED_APPROVERS;
            Activation updated;
            if (activated) {
                updated = new Activation(
                        activation.id(),
                        activation.tenantId(),
                        activation.regionIds(),
                        activation.requestedBy(),
                        activation.reason(),
                        activation.changeTicket(),
                        activation.requestedAt(),
                        activation.approvalExpiresAt(),
                        Map.copyOf(approvals),
                        STATUS_ACTIVE,
                        now,
                        now.plus(properties.getSessionTtl()),
                        null,
                        null,
                        null);
            } else {
                updated = new Activation(
                        activation.id(),
                        activation.tenantId(),
                        activation.regionIds(),
                        activation.requestedBy(),
                        activation.reason(),
                        activation.changeTicket(),
                        activation.requestedAt(),
                        activation.approvalExpiresAt(),
                        Map.copyOf(approvals),
                        STATUS_PENDING,
                        null,
                        null,
                        null,
                        null,
                        null);
            }
            activations.put(updated.id(), updated);
            BreakGlassActivationView view = toView(updated);
            auditLogger.approved(context, view, normalizedNote, activated);
            return view;
        }
    }

    public BreakGlassActivationView revoke(
            TenantContext context, String activationId, String reason) {
        requireEnabled();
        requireConfiguredScope(context);
        String normalizedId = normalizeActivationId(activationId);
        String normalizedReason = (reason == null || reason.isBlank())
                ? "emergency_revoke"
                : validateReason(reason);
        synchronized (lock) {
            Instant now = clock.instant();
            Activation activation = activations.get(normalizedId);
            if (activation == null) {
                auditLogger.revokeDenied(context, normalizedId, "activation_not_found");
                throw BreakGlassException.notFound();
            }
            activation = refresh(activation, now);
            if (STATUS_REVOKED.equals(activation.status())) {
                return toView(activation);
            }
            Activation revoked = new Activation(
                    activation.id(),
                    activation.tenantId(),
                    activation.regionIds(),
                    activation.requestedBy(),
                    activation.reason(),
                    activation.changeTicket(),
                    activation.requestedAt(),
                    activation.approvalExpiresAt(),
                    activation.approvals(),
                    STATUS_REVOKED,
                    activation.activatedAt(),
                    activation.expiresAt(),
                    context.userId(),
                    now,
                    normalizedReason);
            activations.put(revoked.id(), revoked);
            List<String> sessionIds = new ArrayList<>();
            for (Map.Entry<String, String> entry : sessionActivations.entrySet()) {
                if (entry.getValue().equals(revoked.id())) {
                    sessionIds.add(entry.getKey());
                }
            }
            int revokedSessions = 0;
            for (String sessionId : sessionIds) {
                sessionActivations.remove(sessionId);
                if (sessionService.revoke(sessionId).isPresent()) {
                    revokedSessions++;
                }
            }
            BreakGlassActivationView view = toView(revoked);
            auditLogger.revoked(context, view, revokedSessions);
            return view;
        }
    }

    public BreakGlassStatus status(TenantContext context) {
        requireEnabled();
        requireConfiguredScope(context);
        synchronized (lock) {
            Instant now = clock.instant();
            Activation current = currentActivation(now);
            Activation pendingOrActive = currentPendingOrActive(now);
            return new BreakGlassStatus(
                    true,
                    pendingOrActive == null ? null : toView(pendingOrActive),
                    current == null ? null : toView(current),
                    now);
        }
    }

    public LoginResult login(
            String rawAccountId,
            String password,
            UUID requestedRegionId,
            String requestId,
            String userAgent) {
        requireEnabled();
        String account = rawAccountId == null ? "" : rawAccountId.trim();
        if (account.isEmpty() || password == null || password.isEmpty()) {
            throw BreakGlassException.unauthorized("invalid_credentials");
        }
        synchronized (lock) {
            Instant now = clock.instant();
            UUID auditRegion = defaultRegion();
            Activation activation = currentPendingOrActive(now);
            if (activation == null || !STATUS_ACTIVE.equals(activation.status())) {
                auditLogger.loginDenied(
                        properties.getTenantId(),
                        auditRegion,
                        properties.normalizedAccountId(),
                        "activation_inactive",
                        requestId,
                        userAgent);
                throw BreakGlassException.unauthorized("activation_inactive");
            }
            BreakGlassCredential credential = credentialProvider.load().orElse(null);
            if (credential == null) {
                auditLogger.loginDenied(
                        properties.getTenantId(),
                        auditRegion,
                        properties.normalizedAccountId(),
                        "credential_unavailable",
                        requestId,
                        userAgent);
                throw new BreakGlassException(
                        HttpStatus.SERVICE_UNAVAILABLE,
                        "DEP_503",
                        "break-glass 凭证不可用",
                        "credential_unavailable");
            }
            boolean accountMatches = constantTimeEquals(account, credential.accountId())
                    && account.equals(properties.normalizedAccountId());
            boolean passwordMatches = verifyPassword(credential, password);
            if (!accountMatches || !passwordMatches) {
                auditLogger.loginDenied(
                        properties.getTenantId(),
                        auditRegion,
                        properties.normalizedAccountId(),
                        "invalid_credential",
                        requestId,
                        userAgent);
                throw BreakGlassException.unauthorized("invalid_credentials");
            }
            UUID regionId = requestedRegionId == null
                    ? defaultRegion()
                    : requestedRegionId;
            if (!activation.regionIds().contains(regionId)) {
                auditLogger.loginDenied(
                        properties.getTenantId(),
                        regionId,
                        properties.normalizedAccountId(),
                        "region_not_allowed",
                        requestId,
                        userAgent);
                throw BreakGlassException.forbidden("region_not_allowed");
            }
            AuthenticatedIdentity identity = new AuthenticatedIdentity(
                    "break-glass:" + properties.normalizedAccountId(),
                    activation.tenantId(),
                    Set.copyOf(activation.regionIds()),
                    Set.of(Role.ADMIN),
                    false,
                    true);
            OidcSession session = sessionService.createBreakGlass(identity, activation.expiresAt());
            sessionActivations.put(session.sessionId(), activation.id());
            String previousSession = MDC.get(AuditRequestContext.SESSION_MDC_KEY);
            MDC.put(AuditRequestContext.SESSION_MDC_KEY, session.auditSessionId());
            try {
                auditLogger.loginAllowed(
                        activation.tenantId(),
                        regionId,
                        identity.userId(),
                        activation.id(),
                        requestId,
                        userAgent);
            } finally {
                if (previousSession == null) {
                    MDC.remove(AuditRequestContext.SESSION_MDC_KEY);
                } else {
                    MDC.put(AuditRequestContext.SESSION_MDC_KEY, previousSession);
                }
            }
            return new LoginResult(
                    session,
                    activation.id(),
                    regionId,
                    activation.expiresAt(),
                    identity);
        }
    }

    public boolean isSessionActive(String sessionId) {
        if (!properties.isEnabled() || sessionId == null || sessionId.isBlank()) {
            return false;
        }
        String activationId = sessionActivations.get(sessionId);
        if (activationId == null) {
            return false;
        }
        synchronized (lock) {
            Instant now = clock.instant();
            Activation activation = activations.get(activationId);
            if (activation == null) {
                sessionActivations.remove(sessionId);
                return false;
            }
            activation = refresh(activation, now);
            boolean active = STATUS_ACTIVE.equals(activation.status())
                    && activation.expiresAt() != null
                    && now.isBefore(activation.expiresAt());
            if (!active) {
                sessionActivations.remove(sessionId);
                sessionService.revoke(sessionId);
            }
            return active;
        }
    }

    public String activationIdForSession(String sessionId) {
        return sessionActivations.getOrDefault(sessionId, "unknown");
    }

    public void recordOperation(
            OidcSession session,
            TenantContext context,
            String method,
            String path,
            int status) {
        if (session == null || !session.identity().breakGlass()) {
            return;
        }
        auditLogger.accessAllowed(
                new OidcSessionView(
                        context.tenantId(),
                        context.regionId(),
                        context.userId(),
                        context.requestId(),
                        context.userAgent()),
                activationIdForSession(session.sessionId()),
                method,
                path,
                status);
    }

    public void recordDeniedOperation(
            OidcSession session,
            UUID tenantId,
            UUID regionId,
            String method,
            String path,
            String reason,
            String requestId,
            String userAgent) {
        if (session == null || !session.identity().breakGlass()) {
            return;
        }
        auditLogger.accessDenied(
                tenantId,
                regionId,
                session.identity().userId(),
                session.identity().roles(),
                activationIdForSession(session.sessionId()),
                method,
                path,
                reason,
                requestId,
                userAgent);
    }

    private Activation currentPendingOrActive(Instant now) {
        Activation current = currentActivation(now);
        if (current == null) {
            return null;
        }
        if (STATUS_PENDING.equals(current.status()) || STATUS_ACTIVE.equals(current.status())) {
            return current;
        }
        return null;
    }

    private Activation currentActivation(Instant now) {
        if (currentActivationId == null) {
            return null;
        }
        Activation activation = activations.get(currentActivationId);
        if (activation == null) {
            return null;
        }
        return refresh(activation, now);
    }

    private Activation refresh(Activation activation, Instant now) {
        String effective = effectiveStatus(activation, now);
        if (effective.equals(activation.status())) {
            return activation;
        }
        Activation updated = new Activation(
                activation.id(),
                activation.tenantId(),
                activation.regionIds(),
                activation.requestedBy(),
                activation.reason(),
                activation.changeTicket(),
                activation.requestedAt(),
                activation.approvalExpiresAt(),
                activation.approvals(),
                effective,
                activation.activatedAt(),
                activation.expiresAt(),
                activation.revokedBy(),
                activation.revokedAt(),
                activation.revokeReason());
        activations.put(updated.id(), updated);
        if (STATUS_EXPIRED.equals(effective)) {
            auditLogger.expired(updated.tenantId(), activation.regionIds().stream().sorted().findFirst().orElse(null), updated.id());
        }
        return updated;
    }

    private static String effectiveStatus(Activation activation, Instant now) {
        if (STATUS_PENDING.equals(activation.status())
                && !now.isBefore(activation.approvalExpiresAt())) {
            return STATUS_EXPIRED;
        }
        if (STATUS_ACTIVE.equals(activation.status())
                && activation.expiresAt() != null
                && !now.isBefore(activation.expiresAt())) {
            return STATUS_EXPIRED;
        }
        return activation.status();
    }

    private BreakGlassActivationView toView(Activation activation) {
        return new BreakGlassActivationView(
                activation.id(),
                activation.status(),
                activation.tenantId(),
                activation.regionIds(),
                activation.requestedBy(),
                activation.reason(),
                activation.changeTicket(),
                activation.requestedAt(),
                activation.approvalExpiresAt(),
                BreakGlassProperties.REQUIRED_APPROVERS,
                activation.approvals().keySet().stream().sorted().toList(),
                activation.activatedAt(),
                activation.expiresAt(),
                activation.revokedBy(),
                activation.revokedAt(),
                activation.revokeReason());
    }

    private void requireConfiguredScope(TenantContext context) {
        if (!context.tenantId().equals(properties.getTenantId())
                || !properties.getRegionIds().contains(context.regionId())) {
            throw new AccessDeniedException(
                    Permission.AUTH_BREAKGLASS,
                    properties.getTenantId(),
                    context.regionId(),
                    AccessDeniedException.DATA_SCOPE_MISMATCH);
        }
    }

    private void requireEnabled() {
        if (!properties.isEnabled()) {
            throw BreakGlassException.disabled();
        }
    }

    private UUID defaultRegion() {
        return properties.getRegionIds().stream().sorted().findFirst().orElse(null);
    }

    private static String validateReason(String reason) {
        String trimmed = reason == null ? "" : reason.trim();
        if (trimmed.isEmpty() || trimmed.length() > 500) {
            throw BreakGlassException.invalid("reason", "reason 不能为空且不超过 500 字符");
        }
        return trimmed;
    }

    private static String normalizeChangeTicket(String changeTicket) {
        if (changeTicket == null || changeTicket.isBlank()) {
            return null;
        }
        String trimmed = changeTicket.trim();
        if (trimmed.length() > 128) {
            throw BreakGlassException.invalid("changeTicket", "changeTicket 不能超过 128 字符");
        }
        return trimmed;
    }

    private static String normalizeNote(String note) {
        if (note == null) {
            return "";
        }
        String trimmed = note.trim();
        if (trimmed.length() > 500) {
            throw BreakGlassException.invalid("note", "note 不能超过 500 字符");
        }
        return trimmed;
    }

    private static String normalizeActivationId(String activationId) {
        String trimmed = activationId == null ? "" : activationId.trim();
        if (trimmed.isEmpty() || trimmed.length() > 128) {
            throw BreakGlassException.invalid("activationId", "activationId 长度必须在 1 到 128 之间");
        }
        return trimmed;
    }

    private boolean verifyPassword(BreakGlassCredential credential, String password) {
        PBEKeySpec spec = null;
        try {
            spec = new PBEKeySpec(
                    password.toCharArray(),
                    credential.salt(),
                    credential.iterations(),
                    256);
            byte[] derived = SecretKeyFactory.getInstance("PBKDF2WithHmacSHA256")
                    .generateSecret(spec)
                    .getEncoded();
            try {
                return MessageDigest.isEqual(derived, credential.verifier());
            } finally {
                Arrays.fill(derived, (byte) 0);
            }
        } catch (GeneralSecurityException ex) {
            throw new IllegalStateException("PBKDF2 不可用", ex);
        } finally {
            if (spec != null) {
                spec.clearPassword();
            }
        }
    }

    private static boolean constantTimeEquals(String left, String right) {
        byte[] leftBytes = left.getBytes(StandardCharsets.UTF_8);
        byte[] rightBytes = right.getBytes(StandardCharsets.UTF_8);
        return MessageDigest.isEqual(leftBytes, rightBytes);
    }

    private record Activation(
            String id,
            UUID tenantId,
            List<UUID> regionIds,
            String requestedBy,
            String reason,
            String changeTicket,
            Instant requestedAt,
            Instant approvalExpiresAt,
            Map<String, Instant> approvals,
            String status,
            Instant activatedAt,
            Instant expiresAt,
            String revokedBy,
            Instant revokedAt,
            String revokeReason) {
    }

    public record LoginResult(
            OidcSession session,
            String activationId,
            UUID regionId,
            Instant expiresAt,
            AuthenticatedIdentity identity) {
    }

    public record BreakGlassStatus(
            boolean enabled,
            BreakGlassActivationView current,
            BreakGlassActivationView latest,
            Instant serverTime) {
    }
}
