package com.tcgp.controlplane.api;

import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.security.TenantContextFilter;
import com.tcgp.controlplane.security.breakglass.BreakGlassActivationView;
import com.tcgp.controlplane.security.breakglass.BreakGlassException;
import com.tcgp.controlplane.security.breakglass.BreakGlassService;
import com.tcgp.controlplane.security.oidc.OidcAuthProperties;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.util.UUID;
import org.springframework.http.CacheControl;
import org.springframework.http.HttpHeaders;
import org.springframework.http.ResponseCookie;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * BFF break-glass 应急认证与管理端点（ADR-0006 第 6 条）。
 *
 * <p>默认关闭；激活申请与审批需 ADMIN 权限并经 OIDC 会话，请求人不可自批，需两名不同审批人；
 * 应急登录仅在激活窗口内有效，签发与 OIDC 同名的服务端会话 Cookie，所有操作由过滤器强制审计并触发 P1 告警。
 */
@RestController
@RequestMapping("/api/v1/auth/break-glass")
public class BreakGlassController {

    private final AuthorizationService authorizationService;
    private final BreakGlassService breakGlassService;
    private final OidcAuthProperties oidcProperties;
    private final Clock clock;

    public BreakGlassController(
            AuthorizationService authorizationService,
            BreakGlassService breakGlassService,
            OidcAuthProperties oidcProperties,
            Clock clock) {
        this.authorizationService = authorizationService;
        this.breakGlassService = breakGlassService;
        this.oidcProperties = oidcProperties;
        this.clock = clock;
    }

    @PostMapping("/login")
    public ResponseEntity<?> login(
            @RequestBody(required = false) LoginRequest body, jakarta.servlet.http.HttpServletRequest request) {
        if (!breakGlassService.isEnabled()) {
            throw BreakGlassException.disabled();
        }
        if (body == null || body.accountId() == null || body.accountId().isBlank()) {
            throw BreakGlassException.invalid("accountId", "accountId 不能为空");
        }
        if (body.password() == null || body.password().isEmpty() || body.password().length() > 512) {
            throw BreakGlassException.invalid("password", "password 不能为空且不超过 512 字符");
        }
        UUID requestedRegion = parseRegion(body.regionId());
        String requestId = TenantContextFilter.resolveRequestId(request);
        String userAgent = request.getHeader(HttpHeaders.USER_AGENT);
        BreakGlassService.LoginResult result = breakGlassService.login(
                body.accountId(), body.password(), requestedRegion, requestId, userAgent);
        TenantContext context = new TenantContext(
                result.identity().tenantId(),
                result.regionId(),
                result.identity().userId(),
                result.identity().roles(),
                requestId,
                userAgent,
                result.session().auditSessionId());
        Duration remaining = Duration.between(clock.instant(), result.expiresAt());
        if (remaining.isNegative() || remaining.isZero()) {
            remaining = Duration.ofSeconds(1);
        }
        HttpHeaders headers = new HttpHeaders();
        headers.setCacheControl(CacheControl.noStore());
        headers.set(TenantContextFilter.HEADER_TRACE_ID, requestId);
        headers.add(HttpHeaders.SET_COOKIE, cookie(
                oidcProperties.getSessionCookieName(),
                result.session().sessionId(),
                true,
                remaining));
        headers.add(HttpHeaders.SET_COOKIE, cookie(
                oidcProperties.getCsrfCookieName(),
                result.session().csrfToken(),
                false,
                remaining));
        return ResponseEntity.ok()
                .cacheControl(CacheControl.noStore())
                .headers(headers)
                .body(OidcAuthController.SessionResponse.from(context, result.session()));
    }

    @PostMapping("/activations")
    public BreakGlassActivationView requestActivation(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) ActivationRequest body) {
        authorizationService.require(
                context, Permission.AUTH_BREAKGLASS, context.tenantId(), context.regionId());
        if (body == null) {
            throw BreakGlassException.invalid("request", "请求体不能为空");
        }
        return breakGlassService.request(context, body.reason(), body.changeTicket());
    }

    @PostMapping("/activations/{activationId}:approve")
    public BreakGlassActivationView approve(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String activationId,
            @RequestBody(required = false) ApprovalRequest body) {
        authorizationService.require(
                context, Permission.AUTH_BREAKGLASS, context.tenantId(), context.regionId());
        return breakGlassService.approve(context, activationId, body == null ? null : body.note());
    }

    @PostMapping("/activations/{activationId}:revoke")
    public BreakGlassActivationView revoke(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String activationId,
            @RequestBody(required = false) RevokeRequest body) {
        authorizationService.require(
                context, Permission.AUTH_BREAKGLASS, context.tenantId(), context.regionId());
        return breakGlassService.revoke(context, activationId, body == null ? null : body.reason());
    }

    @GetMapping("/status")
    public BreakGlassService.BreakGlassStatus status(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.AUTH_BREAKGLASS, context.tenantId(), context.regionId());
        return breakGlassService.status(context);
    }

    private static UUID parseRegion(String raw) {
        if (raw == null || raw.isBlank()) {
            return null;
        }
        try {
            return UUID.fromString(raw.trim());
        } catch (IllegalArgumentException ex) {
            throw BreakGlassException.invalid("regionId", "regionId 必须为 UUID");
        }
    }

    private String cookie(String name, String value, boolean httpOnly, Duration maxAge) {
        return ResponseCookie.from(name, value)
                .httpOnly(httpOnly)
                .secure(oidcProperties.isCookieSecure())
                .sameSite("Lax")
                .path("/")
                .maxAge(maxAge)
                .build()
                .toString();
    }

    public record LoginRequest(String accountId, String password, String regionId) {
    }

    public record ActivationRequest(String reason, String changeTicket) {
    }

    public record ApprovalRequest(String note) {
    }

    public record RevokeRequest(String reason) {
    }
}
