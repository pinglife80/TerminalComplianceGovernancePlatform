package com.tcgp.controlplane.security;

import com.tcgp.controlplane.api.ApiError;
import com.tcgp.controlplane.audit.AuditRequestContext;
import com.tcgp.controlplane.security.breakglass.BreakGlassService;
import com.tcgp.controlplane.security.oidc.AuthAuditLogger;
import com.tcgp.controlplane.security.oidc.OidcAuthProperties;
import com.tcgp.controlplane.security.oidc.OidcSession;
import com.tcgp.controlplane.security.oidc.OidcSessionService;
import com.tcgp.controlplane.security.oidc.OidcTokens;
import com.tcgp.controlplane.security.apikey.ApiKeyProperties;
import com.tcgp.controlplane.security.apikey.ApiKeyRecord;
import com.tcgp.controlplane.security.apikey.ApiKeyService;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.security.cert.X509Certificate;
import java.time.Instant;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import java.util.regex.Pattern;
import org.slf4j.MDC;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.core.Ordered;
import org.springframework.core.annotation.Order;
import org.springframework.http.MediaType;
import org.springframework.stereotype.Component;
import org.springframework.web.filter.OncePerRequestFilter;
import tools.jackson.databind.ObjectMapper;

/**
 * 强制所有业务请求携带租户与区域上下文，缺失或非法直接返回 422，不进入控制器。
 *
 * <p>OIDC 模式从服务端会话派生身份与区域，忽略任何测试身份请求头，并对写请求校验 CSRF；
 * 未启用 OIDC 时保持测试请求头模式（仅 demo/test）或 fail-closed 401 AUTH_401。
 */
@Component
@Order(Ordered.HIGHEST_PRECEDENCE)
public class TenantContextFilter extends OncePerRequestFilter {

    public static final String HEADER_TENANT = "X-Tenant-Id";
    public static final String HEADER_REGION = "X-Region-Id";
    public static final String HEADER_USER = "X-User-Id";
    public static final String HEADER_ROLES = "X-Roles";
    public static final String HEADER_DEVICE_GROUPS = "X-Device-Groups";
    public static final String HEADER_API_KEY = "X-Api-Key";
    public static final String HEADER_SESSION_ID = "X-Session-Id";
    public static final String HEADER_REQUEST_ID = "X-Request-Id";
    public static final String HEADER_TRACE_PARENT = "traceparent";
    public static final String HEADER_TRACE_ID = "X-Trace-Id";

    static final String CODE_CONTEXT_REQUIRED = "TENANT_CONTEXT_REQUIRED";
    static final String CODE_CONTEXT_INVALID = "TENANT_CONTEXT_INVALID";
    static final String CODE_ROLE_INVALID = "ROLE_INVALID";
    static final String CODE_AUTH_REQUIRED = "AUTH_401";
    static final String CODE_AUTHZ_DENIED = "AUTHZ_403";

    private static final String DEFAULT_USER = "dev-user";
    private static final Pattern TRACE_ID_PATTERN = Pattern.compile("[0-9a-f]{32}");
    private static final Pattern SPAN_ID_PATTERN = Pattern.compile("[0-9a-f]{16}");
    private static final Pattern ZERO_TRACE_ID_PATTERN = Pattern.compile("0{32}");
    private static final Pattern DEVICE_GROUP_PATTERN = Pattern.compile("^[A-Za-z0-9_-]{1,64}$");

    private final ObjectMapper objectMapper;
    private final boolean trustedHeadersEnabled;
    private final OidcAuthProperties oidcProperties;
    private final OidcSessionService oidcSessionService;
    private final AuthAuditLogger authAuditLogger;
    private final BreakGlassService breakGlassService;
    private final ApiKeyProperties apiKeyProperties;
    private final ApiKeyService apiKeyService;

    public TenantContextFilter(
            ObjectMapper objectMapper,
            @Value("${tcgp.security.trusted-headers-enabled:false}") boolean trustedHeadersEnabled,
            OidcAuthProperties oidcProperties,
            OidcSessionService oidcSessionService,
            AuthAuditLogger authAuditLogger,
            BreakGlassService breakGlassService,
            ApiKeyProperties apiKeyProperties,
            ApiKeyService apiKeyService) {
        this.objectMapper = objectMapper;
        this.trustedHeadersEnabled = trustedHeadersEnabled;
        this.oidcProperties = oidcProperties;
        this.oidcSessionService = oidcSessionService;
        this.authAuditLogger = authAuditLogger;
        this.breakGlassService = breakGlassService;
        this.apiKeyProperties = apiKeyProperties;
        this.apiKeyService = apiKeyService;
    }

    @Override
    protected boolean shouldNotFilter(HttpServletRequest request) {
        String path = request.getRequestURI();
        if (path.equals("/api/v1/health")
                || path.equals("/api/v1/nodes/register")
                || path.equals("/api/v1/nodes:health")
                || path.equals("/api/v1/nodes:heartbeat")
                || path.equals("/actuator")
                || path.startsWith("/actuator/")
                || path.startsWith("/error")) {
            return true;
        }
        return path.equals("/api/v1/auth/login")
                || path.equals("/api/v1/auth/callback")
                || path.equals("/api/v1/auth/break-glass/login");
    }

    @Override
    protected void doFilterInternal(
            HttpServletRequest request, HttpServletResponse response, FilterChain filterChain)
            throws ServletException, IOException {
        String requestId = resolveRequestId(request);
        response.setHeader(HEADER_TRACE_ID, requestId);

        String apiKeyRaw = firstNonBlank(request.getHeader(HEADER_API_KEY));
        if (apiKeyRaw != null) {
            doFilterApiKey(request, response, filterChain, requestId, apiKeyRaw);
            return;
        }

        if (oidcProperties.isEnabled()) {
            doFilterOidc(request, response, filterChain, requestId);
            return;
        }
        if (!trustedHeadersEnabled) {
            rejectAuthentication(response, requestId, "请求未通过认证：当前环境不接受测试身份请求头");
            return;
        }

        String tenantRaw = firstNonBlank(request.getHeader(HEADER_TENANT));
        if (tenantRaw == null) {
            reject(response, requestId, CODE_CONTEXT_REQUIRED, "缺少租户上下文请求头", List.of(HEADER_TENANT));
            return;
        }
        UUID tenantId = parseUuid(tenantRaw);
        if (tenantId == null) {
            reject(
                    response,
                    requestId,
                    CODE_CONTEXT_INVALID,
                    "租户上下文格式非法",
                    List.of(HEADER_TENANT + " 必须为 UUID"));
            return;
        }

        String regionRaw = firstNonBlank(request.getHeader(HEADER_REGION));
        if (regionRaw == null) {
            reject(response, requestId, CODE_CONTEXT_REQUIRED, "缺少区域上下文请求头", List.of(HEADER_REGION));
            return;
        }
        UUID regionId = parseUuid(regionRaw);
        if (regionId == null) {
            reject(
                    response,
                    requestId,
                    CODE_CONTEXT_INVALID,
                    "区域上下文格式非法",
                    List.of(HEADER_REGION + " 必须为 UUID"));
            return;
        }

        Set<Role> roles = new LinkedHashSet<>();
        String rolesRaw = firstNonBlank(request.getHeader(HEADER_ROLES));
        if (rolesRaw != null) {
            for (String item : rolesRaw.split(",")) {
                String candidate = item.trim();
                if (candidate.isEmpty()) {
                    continue;
                }
                Role role = Role.from(candidate).orElse(null);
                if (role == null) {
                    reject(
                            response,
                            requestId,
                            CODE_ROLE_INVALID,
                            "角色名称非法",
                            List.of(HEADER_ROLES + " 含未知角色: " + candidate));
                    return;
                }
                roles.add(role);
            }
        }

        Set<String> deviceGroups = new LinkedHashSet<>();
        String deviceGroupsRaw = firstNonBlank(request.getHeader(HEADER_DEVICE_GROUPS));
        if (deviceGroupsRaw != null) {
            for (String item : deviceGroupsRaw.split(",")) {
                String candidate = item.trim();
                if (candidate.isEmpty()) {
                    continue;
                }
                if (!TenantContext.ALL_DEVICE_GROUPS.equals(candidate)
                        && !DEVICE_GROUP_PATTERN.matcher(candidate).matches()) {
                    reject(
                            response,
                            requestId,
                            CODE_CONTEXT_INVALID,
                            "设备组上下文格式非法",
                            List.of(HEADER_DEVICE_GROUPS + " 仅允许字母、数字、下划线、连字符（1-64 字符）或 *"));
                    return;
                }
                deviceGroups.add(candidate);
            }
        }

        String userId = firstNonBlank(request.getHeader(HEADER_USER));
        String sessionHeader = firstNonBlank(request.getHeader(HEADER_SESSION_ID));
        String sessionId = sessionHeader == null
                ? null
                : sessionHeader.length() <= 128 ? sessionHeader : sessionHeader.substring(0, 128);
        TenantContext context = new TenantContext(
                tenantId,
                regionId,
                userId == null ? DEFAULT_USER : userId,
                roles,
                requestId,
                firstNonBlank(request.getHeader(org.springframework.http.HttpHeaders.USER_AGENT)),
                sessionId,
                deviceGroups);
        proceed(filterChain, request, response, context, requestId);
    }

    /**
     * 机器身份认证（FR-GOV-03、§6.1/§8.2）：X-Api-Key 哈希查找，强制租户/区域绑定与角色 scope，
     * 忽略客户端伪造的 X-Tenant-Id/X-Region-Id/X-Roles/X-User-Id；默认要求 mTLS 客户端证书。
     */
    private void doFilterApiKey(
            HttpServletRequest request,
            HttpServletResponse response,
            FilterChain filterChain,
            String requestId,
            String rawKey)
            throws ServletException, IOException {
        if (!apiKeyProperties.isEnabled()) {
            rejectAuthentication(response, requestId, "API Key 认证未启用");
            return;
        }
        if (apiKeyProperties.isRequireMtls() && !hasClientCertificate(request)) {
            rejectAuthentication(response, requestId, "API Key 机器调用要求 mTLS 客户端证书");
            return;
        }
        Optional<ApiKeyRecord> maybeRecord = apiKeyService.lookup(rawKey);
        if (maybeRecord.isEmpty()) {
            rejectAuthentication(response, requestId, "API Key 无效");
            return;
        }
        ApiKeyRecord record = maybeRecord.get();
        Instant now = Instant.now();
        String userAgent = firstNonBlank(request.getHeader(org.springframework.http.HttpHeaders.USER_AGENT));
        String actor = "apikey:" + record.apiKeyId();
        if (!apiKeyService.activeAt(record, now)) {
            authAuditLogger.denied(
                    record.tenantId(),
                    record.regionId(),
                    actor,
                    record.roles(),
                    "auth.api_key",
                    record.revoked() ? "api_key_revoked" : "api_key_expired",
                    requestId,
                    userAgent);
            rejectAuthentication(response, requestId, "API Key 已吊销或已过期");
            return;
        }

        String tenantRaw = firstNonBlank(request.getHeader(HEADER_TENANT));
        if (tenantRaw != null) {
            UUID requestedTenant = parseUuid(tenantRaw);
            if (requestedTenant == null) {
                reject(
                        response,
                        requestId,
                        CODE_CONTEXT_INVALID,
                        "租户上下文格式非法",
                        List.of(HEADER_TENANT + " 必须为 UUID"));
                return;
            }
            if (!requestedTenant.equals(record.tenantId())) {
                authAuditLogger.denied(
                        record.tenantId(),
                        record.regionId(),
                        actor,
                        record.roles(),
                        "auth.context",
                        "api_key_tenant_not_allowed",
                        requestId,
                        userAgent);
                rejectForbidden(
                        response,
                        requestId,
                        "API Key 无权访问该租户",
                        HEADER_TENANT,
                        "API Key 仅绑定签发时的租户");
                return;
            }
        }

        UUID regionId = record.regionId();
        String regionRaw = firstNonBlank(request.getHeader(HEADER_REGION));
        if (regionRaw != null) {
            UUID requestedRegion = parseUuid(regionRaw);
            if (requestedRegion == null) {
                reject(
                        response,
                        requestId,
                        CODE_CONTEXT_INVALID,
                        "区域上下文格式非法",
                        List.of(HEADER_REGION + " 必须为 UUID"));
                return;
            }
            if (!requestedRegion.equals(record.regionId())) {
                authAuditLogger.denied(
                        record.tenantId(),
                        requestedRegion,
                        actor,
                        record.roles(),
                        "auth.context",
                        "api_key_region_not_allowed",
                        requestId,
                        userAgent);
                rejectForbidden(
                        response,
                        requestId,
                        "API Key 无权访问该区域",
                        HEADER_REGION,
                        "API Key 仅绑定签发时的区域");
                return;
            }
            regionId = requestedRegion;
        }

        apiKeyService.touchLastUsed(record, now);
        TenantContext context = new TenantContext(
                record.tenantId(), regionId, actor, record.roles(), requestId, userAgent);
        proceed(filterChain, request, response, context, requestId);
    }

    private static boolean hasClientCertificate(HttpServletRequest request) {
        Object certs = request.getAttribute("jakarta.servlet.request.X509Certificate");
        if (certs == null) {
            certs = request.getAttribute("javax.servlet.request.X509Certificate");
        }
        return certs instanceof X509Certificate[] chain && chain.length > 0;
    }

    private void doFilterOidc(
            HttpServletRequest request,
            HttpServletResponse response,
            FilterChain filterChain,
            String requestId)
            throws ServletException, IOException {
        String sessionId = OidcTokens.readCookie(request, oidcProperties.getSessionCookieName());
        if (sessionId == null) {
            rejectAuthentication(response, requestId, "未登录或会话已过期");
            return;
        }
        Optional<OidcSession> maybeSession = oidcSessionService.resolve(sessionId);
        if (maybeSession.isEmpty()) {
            rejectAuthentication(response, requestId, "未登录或会话已过期");
            return;
        }
        OidcSession session = maybeSession.get();
        String userAgent = firstNonBlank(
                request.getHeader(org.springframework.http.HttpHeaders.USER_AGENT));
        UUID auditRegion = session.identity().regionIds().stream().sorted().findFirst().orElse(null);
        if (session.identity().breakGlass() && !breakGlassService.isSessionActive(session.sessionId())) {
            oidcSessionService.revoke(session.sessionId());
            rejectAuthentication(response, requestId, "应急会话已失效或已吊销");
            return;
        }

        if (isMutating(request.getMethod())) {
            String csrfHeader = firstNonBlank(request.getHeader(oidcProperties.getCsrfHeaderName()));
            if (!OidcTokens.constantTimeEquals(session.csrfToken(), csrfHeader)) {
                authAuditLogger.denied(
                        session.identity().tenantId(),
                        auditRegion,
                        session.identity().userId(),
                        session.identity().roles(),
                        "auth.csrf",
                        "csrf_token_invalid",
                        requestId,
                        userAgent);
                breakGlassService.recordDeniedOperation(
                        session,
                        session.identity().tenantId(),
                        auditRegion,
                        request.getMethod(),
                        request.getRequestURI(),
                        "csrf_token_invalid",
                        requestId,
                        userAgent);
                rejectForbidden(
                        response,
                        requestId,
                        "CSRF 校验失败",
                        oidcProperties.getCsrfHeaderName(),
                        "请求头缺失或与双提交令牌不一致");
                return;
            }
        }

        UUID regionId = resolveOidcRegion(session, request, response, requestId, userAgent);
        if (regionId == null) {
            return;
        }
        TenantContext context = new TenantContext(
                session.identity().tenantId(),
                regionId,
                session.identity().userId(),
                session.identity().roles(),
                requestId,
                userAgent,
                session.auditSessionId(),
                session.identity().deviceGroups());
        if (session.identity().breakGlass()) {
            proceedBreakGlass(filterChain, request, response, context, requestId, session);
        } else {
            proceed(filterChain, request, response, context, requestId);
        }
    }

    private UUID resolveOidcRegion(
            OidcSession session,
            HttpServletRequest request,
            HttpServletResponse response,
            String requestId,
            String userAgent)
            throws IOException {
        String regionRaw = firstNonBlank(request.getHeader(HEADER_REGION));
        if (regionRaw == null) {
            UUID fallback = session.identity().regionIds().stream().sorted().findFirst().orElse(null);
            if (fallback == null) {
                rejectAuthentication(response, requestId, "会话未授权任何区域");
            }
            return fallback;
        }
        UUID requested = parseUuid(regionRaw);
        if (requested == null) {
            reject(
                    response,
                    requestId,
                    CODE_CONTEXT_INVALID,
                    "区域上下文格式非法",
                    List.of(HEADER_REGION + " 必须为 UUID"));
            return null;
        }
        if (!session.identity().regionIds().contains(requested)) {
            authAuditLogger.denied(
                    session.identity().tenantId(),
                    requested,
                    session.identity().userId(),
                    session.identity().roles(),
                    "auth.context",
                    "region_not_allowed",
                    requestId,
                    userAgent);
            breakGlassService.recordDeniedOperation(
                    session,
                    session.identity().tenantId(),
                    requested,
                    request.getMethod(),
                    request.getRequestURI(),
                    "region_not_allowed",
                    requestId,
                    userAgent);
            rejectForbidden(
                    response,
                    requestId,
                    "无权限或越域访问",
                    "regionId",
                    "请求区域不在会话授权范围内");
            return null;
        }
        return requested;
    }

    private void proceed(
            FilterChain filterChain,
            HttpServletRequest request,
            HttpServletResponse response,
            TenantContext context,
            String requestId)
            throws ServletException, IOException {
        request.setAttribute(TenantContext.ATTRIBUTE, context);
        MDC.put("traceId", requestId);
        String previousSession = MDC.get(AuditRequestContext.SESSION_MDC_KEY);
        if (context.sessionId() != null) {
            MDC.put(AuditRequestContext.SESSION_MDC_KEY, context.sessionId());
        }
        try {
            filterChain.doFilter(request, response);
        } finally {
            MDC.remove("traceId");
            if (context.sessionId() != null) {
                if (previousSession == null) {
                    MDC.remove(AuditRequestContext.SESSION_MDC_KEY);
                } else {
                    MDC.put(AuditRequestContext.SESSION_MDC_KEY, previousSession);
                }
            }
            request.removeAttribute(TenantContext.ATTRIBUTE);
        }
    }

    private void proceedBreakGlass(
            FilterChain filterChain,
            HttpServletRequest request,
            HttpServletResponse response,
            TenantContext context,
            String requestId,
            OidcSession session)
            throws ServletException, IOException {
        request.setAttribute(TenantContext.ATTRIBUTE, context);
        MDC.put("traceId", requestId);
        String previousSession = MDC.get(AuditRequestContext.SESSION_MDC_KEY);
        if (context.sessionId() != null) {
            MDC.put(AuditRequestContext.SESSION_MDC_KEY, context.sessionId());
        }
        int status = 500;
        try {
            filterChain.doFilter(request, response);
            status = response.getStatus();
        } finally {
            try {
                breakGlassService.recordOperation(
                        session, context, request.getMethod(), request.getRequestURI(), status);
            } finally {
                MDC.remove("traceId");
                if (context.sessionId() != null) {
                    if (previousSession == null) {
                        MDC.remove(AuditRequestContext.SESSION_MDC_KEY);
                    } else {
                        MDC.put(AuditRequestContext.SESSION_MDC_KEY, previousSession);
                    }
                }
                request.removeAttribute(TenantContext.ATTRIBUTE);
            }
        }
    }

    private static boolean isMutating(String method) {
        if (method == null) {
            return false;
        }
        String normalized = method.toUpperCase(Locale.ROOT);
        return normalized.equals("POST")
                || normalized.equals("PUT")
                || normalized.equals("PATCH")
                || normalized.equals("DELETE");
    }

    private void rejectAuthentication(
            HttpServletResponse response, String requestId, String message) throws IOException {
        response.setStatus(401);
        response.setCharacterEncoding("UTF-8");
        response.setContentType(MediaType.APPLICATION_JSON_VALUE);
        ApiError error = ApiError.of(CODE_AUTH_REQUIRED, message, requestId, false);
        objectMapper.writeValue(response.getWriter(), error);
    }

    private void rejectForbidden(
            HttpServletResponse response,
            String requestId,
            String message,
            String field,
            String reason)
            throws IOException {
        response.setStatus(403);
        response.setCharacterEncoding("UTF-8");
        response.setContentType(MediaType.APPLICATION_JSON_VALUE);
        ApiError error = new ApiError(
                CODE_AUTHZ_DENIED,
                message,
                List.of(new ApiError.Detail(field, reason)),
                requestId,
                false);
        objectMapper.writeValue(response.getWriter(), error);
    }

    private void reject(
            HttpServletResponse response, String requestId, String code, String message, List<String> details)
            throws IOException {
        response.setStatus(422);
        response.setCharacterEncoding("UTF-8");
        response.setContentType(MediaType.APPLICATION_JSON_VALUE);
        List<ApiError.Detail> errorDetails = details.stream()
                .map(detail -> new ApiError.Detail("request", detail))
                .toList();
        ApiError error = new ApiError(code, message, errorDetails, requestId, false);
        objectMapper.writeValue(response.getWriter(), error);
    }

    public static String resolveRequestId(HttpServletRequest request) {
        String requestId = firstNonBlank(request.getHeader(HEADER_REQUEST_ID));
        String traceId = resolveTraceId(request);
        if (traceId != null) {
            requestId = traceId;
        }
        if (requestId == null) {
            requestId = UUID.randomUUID().toString();
        }
        return requestId;
    }

    /**
     * 依次从 W3C traceparent 与 X-Trace-Id 提取 trace_id；非法值忽略，由请求号兜底。
     */
    static String resolveTraceId(HttpServletRequest request) {
        String traceParent = firstNonBlank(request.getHeader(HEADER_TRACE_PARENT));
        if (traceParent != null) {
            String[] parts = traceParent.split("-");
            if (parts.length == 4
                    && "00".equals(parts[0])
                    && validTraceId(parts[1])
                    && SPAN_ID_PATTERN.matcher(parts[2]).matches()) {
                return parts[1];
            }
        }
        String traceId = firstNonBlank(request.getHeader(HEADER_TRACE_ID));
        if (traceId != null && validTraceId(traceId)) {
            return traceId;
        }
        return null;
    }

    private static boolean validTraceId(String value) {
        return value != null
                && TRACE_ID_PATTERN.matcher(value).matches()
                && !ZERO_TRACE_ID_PATTERN.matcher(value).matches();
    }

    private static UUID parseUuid(String raw) {
        if (raw.length() > 64) {
            return null;
        }
        try {
            return UUID.fromString(raw);
        } catch (IllegalArgumentException ex) {
            return null;
        }
    }

    private static String firstNonBlank(String value) {
        if (value == null) {
            return null;
        }
        String trimmed = value.trim();
        return trimmed.isEmpty() ? null : trimmed;
    }
}
