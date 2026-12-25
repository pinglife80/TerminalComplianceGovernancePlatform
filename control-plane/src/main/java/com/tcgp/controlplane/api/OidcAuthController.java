package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditRequestContext;
import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.security.TenantContextFilter;
import com.tcgp.controlplane.security.oidc.AuthAuditLogger;
import com.tcgp.controlplane.security.oidc.AuthenticatedIdentity;
import com.tcgp.controlplane.security.oidc.GroupRoleMapper;
import com.tcgp.controlplane.security.oidc.JwtVerifier;
import com.tcgp.controlplane.security.oidc.OidcAuthExceptions.InvalidIdTokenException;
import com.tcgp.controlplane.security.oidc.OidcAuthExceptions.OidcTokenExchangeException;
import com.tcgp.controlplane.security.oidc.OidcAuthExceptions.OidcUnavailableException;
import com.tcgp.controlplane.security.oidc.OidcAuthProperties;
import com.tcgp.controlplane.security.oidc.OidcAuthenticationResult;
import com.tcgp.controlplane.security.oidc.OidcClient;
import com.tcgp.controlplane.security.oidc.OidcRefreshResult;
import com.tcgp.controlplane.security.oidc.OidcSession;
import com.tcgp.controlplane.security.oidc.OidcSessionService;
import com.tcgp.controlplane.security.oidc.OidcStateStore;
import com.tcgp.controlplane.security.oidc.OidcStateStore.ConsumeResult;
import com.tcgp.controlplane.security.oidc.OidcStateStore.ConsumeStatus;
import com.tcgp.controlplane.security.oidc.OidcStateStore.PendingAuthorization;
import com.tcgp.controlplane.security.oidc.OidcTokenResponse;
import com.tcgp.controlplane.security.oidc.OidcTokens;
import com.tcgp.controlplane.security.oidc.VerifiedIdToken;
import jakarta.servlet.http.HttpServletRequest;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.slf4j.MDC;
import org.springframework.http.CacheControl;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseCookie;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * BFF OIDC 认证端点：Authorization Code + PKCE 登录、会话查询、刷新与 RP-initiated 登出。
 *
 * <p>按 ADR-0006 实现，未启用时返回 503，避免误用默认关闭能力。
 */
@RestController
@RequestMapping("/api/v1/auth")
public class OidcAuthController {

    private static final String AUTH_TX_PATH = "/api/v1/auth";

    private final OidcAuthProperties properties;
    private final OidcClient oidcClient;
    private final JwtVerifier jwtVerifier;
    private final GroupRoleMapper groupRoleMapper;
    private final OidcSessionService sessionService;
    private final OidcStateStore stateStore;
    private final AuthAuditLogger authAuditLogger;
    private final Clock clock;

    public OidcAuthController(
            OidcAuthProperties properties,
            OidcClient oidcClient,
            JwtVerifier jwtVerifier,
            GroupRoleMapper groupRoleMapper,
            OidcSessionService sessionService,
            OidcStateStore stateStore,
            AuthAuditLogger authAuditLogger,
            Clock clock) {
        this.properties = properties;
        this.oidcClient = oidcClient;
        this.jwtVerifier = jwtVerifier;
        this.groupRoleMapper = groupRoleMapper;
        this.sessionService = sessionService;
        this.stateStore = stateStore;
        this.authAuditLogger = authAuditLogger;
        this.clock = clock;
    }

    @GetMapping("/login")
    public ResponseEntity<?> login(HttpServletRequest request) {
        String requestId = TenantContextFilter.resolveRequestId(request);
        String userAgent = userAgent(request);
        if (!properties.isEnabled()) {
            return disabled(requestId);
        }
        PendingAuthorization pending = sessionService.newPendingAuthorization();
        String authorizationUrl;
        try {
            authorizationUrl = oidcClient.authorizationUrl(
                    pending.state(), pending.nonce(), OidcTokens.codeChallenge(pending.codeVerifier()));
            stateStore.put(pending, clock.instant());
        } catch (OidcUnavailableException ex) {
            authAuditLogger.loginDenied(
                    null, null, "anonymous", "idp_unavailable", requestId, userAgent);
            return apiError(
                    HttpStatus.SERVICE_UNAVAILABLE,
                    "DEP_503",
                    "IdP 暂时不可用",
                    List.of(new ApiError.Detail("reason", "idp_unavailable")),
                    requestId,
                    true);
        }
        HttpHeaders headers = new HttpHeaders();
        headers.set(HttpHeaders.LOCATION, authorizationUrl);
        headers.setCacheControl(CacheControl.noStore());
        headers.set(TenantContextFilter.HEADER_TRACE_ID, requestId);
        headers.add(HttpHeaders.SET_COOKIE, cookie(
                properties.getAuthTxCookieName(),
                pending.txToken(),
                true,
                AUTH_TX_PATH,
                properties.getAuthRequestTtl()));
        return ResponseEntity.status(HttpStatus.FOUND).headers(headers).build();
    }

    @GetMapping("/callback")
    public ResponseEntity<?> callback(
            @RequestParam(required = false) String code,
            @RequestParam(required = false) String state,
            @RequestParam(required = false) String error,
            @RequestParam(name = "error_description", required = false) String errorDescription,
            HttpServletRequest request) {
        String requestId = TenantContextFilter.resolveRequestId(request);
        String userAgent = userAgent(request);
        if (!properties.isEnabled()) {
            return disabled(requestId);
        }
        if (error != null && !error.isBlank()) {
            String reason = sanitize(error);
            authAuditLogger.loginDenied(null, null, "unknown", "idp_error:" + reason, requestId, userAgent);
            List<ApiError.Detail> details = new ArrayList<>();
            details.add(new ApiError.Detail("error", reason));
            if (errorDescription != null && !errorDescription.isBlank()) {
                details.add(new ApiError.Detail("error_description", sanitize(errorDescription)));
            }
            return apiError(
                    HttpStatus.UNAUTHORIZED, "AUTH_401", "登录被 IdP 拒绝", details, requestId, false);
        }
        String txCookie = OidcTokens.readCookie(request, properties.getAuthTxCookieName());
        ConsumeResult consumed = stateStore.consume(state, txCookie, clock.instant());
        if (consumed.status() != ConsumeStatus.OK) {
            String reason = consumed.status() == ConsumeStatus.TX_MISMATCH
                    ? "state_tx_mismatch"
                    : "state_invalid_or_expired";
            authAuditLogger.loginDenied(null, null, "unknown", reason, requestId, userAgent);
            return authRejected(requestId, reason);
        }
        PendingAuthorization pending = consumed.authorization();
        if (code == null || code.isBlank()) {
            authAuditLogger.loginDenied(null, null, "unknown", "code_missing", requestId, userAgent);
            return authRejected(requestId, "code_missing");
        }
        OidcTokenResponse tokens;
        try {
            tokens = oidcClient.exchangeCode(code, pending.codeVerifier());
        } catch (OidcTokenExchangeException ex) {
            authAuditLogger.loginDenied(
                    null, null, "unknown", "token_exchange:" + ex.error(), requestId, userAgent);
            return authRejected(requestId, "token_exchange:" + sanitize(ex.error()));
        } catch (OidcUnavailableException ex) {
            authAuditLogger.loginDenied(null, null, "unknown", "idp_unavailable", requestId, userAgent);
            return apiError(
                    HttpStatus.SERVICE_UNAVAILABLE,
                    "DEP_503",
                    "IdP 暂时不可用",
                    List.of(new ApiError.Detail("reason", "idp_unavailable")),
                    requestId,
                    true);
        }
        VerifiedIdToken verified;
        try {
            verified = jwtVerifier.verify(tokens.idToken(), pending.nonce(), true);
        } catch (InvalidIdTokenException ex) {
            authAuditLogger.loginDenied(
                    null, null, "unknown", "id_token:" + ex.reason(), requestId, userAgent);
            return authRejected(requestId, "id_token:" + sanitize(ex.reason()));
        } catch (OidcUnavailableException ex) {
            authAuditLogger.loginDenied(null, null, "unknown", "idp_unavailable", requestId, userAgent);
            return apiError(
                    HttpStatus.SERVICE_UNAVAILABLE,
                    "DEP_503",
                    "IdP 暂时不可用",
                    List.of(new ApiError.Detail("reason", "idp_unavailable")),
                    requestId,
                    true);
        }
        OidcAuthenticationResult mapped =
                groupRoleMapper.map(verified.subject(), verified.claims());
        if (mapped instanceof OidcAuthenticationResult.Denied denied) {
            authAuditLogger.loginDenied(
                    denied.auditTenantId(),
                    denied.auditRegionId(),
                    denied.actor(),
                    denied.code(),
                    requestId,
                    userAgent);
            return apiError(
                    HttpStatus.UNAUTHORIZED,
                    "AUTH_401",
                    "登录被拒绝",
                    List.of(
                            new ApiError.Detail("reason", denied.code()),
                            new ApiError.Detail("message", denied.message())),
                    requestId,
                    false);
        }
        AuthenticatedIdentity identity = ((OidcAuthenticationResult.Allowed) mapped).identity();
        OidcSession session = sessionService.create(identity, tokens, pending.nonce());
        String previousSession = MDC.get(AuditRequestContext.SESSION_MDC_KEY);
        MDC.put(AuditRequestContext.SESSION_MDC_KEY, session.auditSessionId());
        try {
            authAuditLogger.loginAllowed(
                    identity, requestId, userAgent, "mfa=" + identity.mfaVerified());
        } finally {
            if (previousSession == null) {
                MDC.remove(AuditRequestContext.SESSION_MDC_KEY);
            } else {
                MDC.put(AuditRequestContext.SESSION_MDC_KEY, previousSession);
            }
        }

        HttpHeaders headers = new HttpHeaders();
        headers.set(HttpHeaders.LOCATION, properties.getPostLoginRedirect());
        headers.setCacheControl(CacheControl.noStore());
        headers.set(TenantContextFilter.HEADER_TRACE_ID, requestId);
        headers.add(HttpHeaders.SET_COOKIE, cookie(
                properties.getSessionCookieName(),
                session.sessionId(),
                true,
                "/",
                properties.getSessionAbsoluteTtl()));
        headers.add(HttpHeaders.SET_COOKIE, cookie(
                properties.getCsrfCookieName(),
                session.csrfToken(),
                false,
                "/",
                properties.getSessionAbsoluteTtl()));
        headers.add(HttpHeaders.SET_COOKIE, clearCookie(
                properties.getAuthTxCookieName(), true, AUTH_TX_PATH));
        return ResponseEntity.status(HttpStatus.FOUND).headers(headers).build();
    }

    @GetMapping("/session")
    public ResponseEntity<?> session(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            HttpServletRequest request) {
        String requestId = context.requestId();
        if (!properties.isEnabled()) {
            return disabled(requestId);
        }
        Optional<OidcSession> session = sessionService.resolve(
                OidcTokens.readCookie(request, properties.getSessionCookieName()));
        if (session.isEmpty()) {
            return authRejected(requestId, "session_expired");
        }
        return ResponseEntity.ok()
                .cacheControl(CacheControl.noStore())
                .header(TenantContextFilter.HEADER_TRACE_ID, requestId)
                .body(SessionResponse.from(context, session.get()));
    }

    @PostMapping("/logout")
    public ResponseEntity<?> logout(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            HttpServletRequest request) {
        String requestId = context.requestId();
        if (!properties.isEnabled()) {
            return disabled(requestId);
        }
        Optional<OidcSession> revoked = sessionService.revoke(
                OidcTokens.readCookie(request, properties.getSessionCookieName()));
        String logoutUrl = null;
        if (revoked.isPresent() && !revoked.get().identity().breakGlass()) {
            try {
                logoutUrl = oidcClient.endSessionUrl(revoked.get().idToken());
            } catch (OidcUnavailableException ex) {
                logoutUrl = null;
            }
        }
        authAuditLogger.logout(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                requestId,
                context.userAgent());
        HttpHeaders headers = new HttpHeaders();
        headers.add(HttpHeaders.SET_COOKIE, clearCookie(properties.getSessionCookieName(), true, "/"));
        headers.add(HttpHeaders.SET_COOKIE, clearCookie(properties.getCsrfCookieName(), false, "/"));
        return ResponseEntity.ok()
                .cacheControl(CacheControl.noStore())
                .headers(headers)
                .body(new LogoutResponse(logoutUrl, properties.getPostLogoutRedirect()));
    }

    @PostMapping("/refresh")
    public ResponseEntity<?> refresh(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            HttpServletRequest request) {
        String requestId = context.requestId();
        if (!properties.isEnabled()) {
            return disabled(requestId);
        }
        String sessionId = OidcTokens.readCookie(request, properties.getSessionCookieName());
        if (sessionId == null) {
            return authRejected(requestId, "session_missing");
        }
        OidcRefreshResult result = sessionService.refresh(sessionId);
        if (result instanceof OidcRefreshResult.Unavailable) {
            return apiError(
                    HttpStatus.SERVICE_UNAVAILABLE,
                    "DEP_503",
                    "IdP 暂时不可用",
                    List.of(new ApiError.Detail("reason", "idp_unavailable")),
                    requestId,
                    true);
        }
        if (result instanceof OidcRefreshResult.Denied denied) {
            authAuditLogger.denied(
                    context.tenantId(),
                    context.regionId(),
                    context.userId(),
                    context.roles(),
                    "auth.refresh",
                    denied.code(),
                    requestId,
                    context.userAgent());
            HttpHeaders headers = new HttpHeaders();
            headers.add(HttpHeaders.SET_COOKIE, clearCookie(properties.getSessionCookieName(), true, "/"));
            headers.add(HttpHeaders.SET_COOKIE, clearCookie(properties.getCsrfCookieName(), false, "/"));
            return ResponseEntity.status(HttpStatus.UNAUTHORIZED)
                    .cacheControl(CacheControl.noStore())
                    .headers(headers)
                    .body(new ApiError(
                            "AUTH_401",
                            "会话刷新被拒绝",
                            List.of(
                                    new ApiError.Detail("reason", denied.code()),
                                    new ApiError.Detail("message", denied.message())),
                            requestId,
                            false));
        }
        OidcRefreshResult.Refreshed refreshed = (OidcRefreshResult.Refreshed) result;
        OidcSession session = refreshed.session();
        if (!session.identity().regionIds().contains(context.regionId())) {
            sessionService.revoke(sessionId);
            authAuditLogger.denied(
                    context.tenantId(),
                    context.regionId(),
                    context.userId(),
                    session.identity().roles(),
                    "auth.refresh",
                    "context_region_revoked",
                    requestId,
                    context.userAgent());
            return authRejected(requestId, "context_region_revoked");
        }
        if (!session.identity().roles().equals(refreshed.previousRoles())) {
            authAuditLogger.roleChanged(
                    context.tenantId(),
                    context.regionId(),
                    context.userId(),
                    session.identity().roles(),
                    refreshed.previousRoles(),
                    session.identity().roles(),
                    requestId,
                    context.userAgent());
        }
        long remainingSeconds = Math.max(
                1,
                Duration.between(clock.instant(), session.absoluteExpiresAt()).toSeconds());
        HttpHeaders headers = new HttpHeaders();
        headers.add(HttpHeaders.SET_COOKIE, cookie(
                properties.getSessionCookieName(),
                session.sessionId(),
                true,
                "/",
                Duration.ofSeconds(remainingSeconds)));
        headers.add(HttpHeaders.SET_COOKIE, cookie(
                properties.getCsrfCookieName(),
                session.csrfToken(),
                false,
                "/",
                Duration.ofSeconds(remainingSeconds)));
        TenantContext refreshedContext = new TenantContext(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                session.identity().roles(),
                requestId,
                context.userAgent(),
                session.auditSessionId());
        return ResponseEntity.ok()
                .cacheControl(CacheControl.noStore())
                .headers(headers)
                .body(SessionResponse.from(refreshedContext, session));
    }

    private ResponseEntity<ApiError> disabled(String requestId) {
        return apiError(
                HttpStatus.SERVICE_UNAVAILABLE,
                "DEP_503",
                "OIDC 认证未启用",
                List.of(new ApiError.Detail("reason", "oidc_disabled")),
                requestId,
                false);
    }

    private ResponseEntity<ApiError> authRejected(String requestId, String reason) {
        return apiError(
                HttpStatus.UNAUTHORIZED,
                "AUTH_401",
                "未通过认证",
                List.of(new ApiError.Detail("reason", sanitize(reason))),
                requestId,
                false);
    }

    private static ResponseEntity<ApiError> apiError(
            HttpStatus status,
            String code,
            String message,
            List<ApiError.Detail> details,
            String requestId,
            boolean retryable) {
        return ResponseEntity.status(status)
                .cacheControl(CacheControl.noStore())
                .header(TenantContextFilter.HEADER_TRACE_ID, requestId)
                .body(new ApiError(code, message, details, requestId, retryable));
    }

    private String cookie(
            String name, String value, boolean httpOnly, String path, Duration maxAge) {
        return ResponseCookie.from(name, value)
                .httpOnly(httpOnly)
                .secure(properties.isCookieSecure())
                .sameSite("Lax")
                .path(path)
                .maxAge(maxAge)
                .build()
                .toString();
    }

    private String clearCookie(String name, boolean httpOnly, String path) {
        return ResponseCookie.from(name, "")
                .httpOnly(httpOnly)
                .secure(properties.isCookieSecure())
                .sameSite("Lax")
                .path(path)
                .maxAge(Duration.ZERO)
                .build()
                .toString();
    }

    private static String userAgent(HttpServletRequest request) {
        return request.getHeader(HttpHeaders.USER_AGENT);
    }

    private static String sanitize(String value) {
        if (value == null) {
            return "";
        }
        String trimmed = value.trim().replaceAll("[\\r\\n\\t]", " ");
        return trimmed.length() > 120 ? trimmed.substring(0, 120) : trimmed;
    }

    public record SessionResponse(
            String userId,
            UUID tenantId,
            UUID regionId,
            List<UUID> regions,
            List<String> roles,
            String csrfToken,
            boolean mfaVerified,
            Instant absoluteExpiresAt,
            Instant idleExpiresAt) {

        static SessionResponse from(TenantContext context, OidcSession session) {
            List<UUID> regions = session.identity().regionIds().stream().sorted().toList();
            List<String> roles = session.identity().roles().stream()
                    .map(Enum::name)
                    .sorted()
                    .toList();
            return new SessionResponse(
                    session.identity().userId(),
                    session.identity().tenantId(),
                    context.regionId(),
                    regions,
                    roles,
                    session.csrfToken(),
                    session.identity().mfaVerified(),
                    session.absoluteExpiresAt(),
                    session.idleExpiresAt());
        }
    }

    public record LogoutResponse(String logoutUrl, String postLogoutRedirect) {
    }
}
