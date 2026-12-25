package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.control.EmergencyModeService;
import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.security.TenantContextFilter;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.springframework.core.Ordered;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.stereotype.Component;
import org.springframework.web.filter.OncePerRequestFilter;
import tools.jackson.databind.ObjectMapper;

/**
 * 只读模式写操作闸门（系统设计 §11.4）：只读模式生效期间冻结控制面非豁免写接口，
 * 返回 503 READ_ONLY_MODE 并写审计；应急控制、认证与节点心跳/注册保持可用。
 */
@Component
@Order(Ordered.HIGHEST_PRECEDENCE + 10)
public class ReadOnlyModeFilter extends OncePerRequestFilter {

    private static final Set<String> SAFE_METHODS = Set.of("GET", "HEAD", "OPTIONS", "TRACE");
    private static final List<String> EXEMPT_PREFIXES = List.of(
            "/api/v1/control/",
            "/api/v1/auth/",
            "/api/v1/nodes/",
            "/api/v1/nodes:",
            "/api/v1/health");

    private final EmergencyModeService emergencyModeService;
    private final AuditSink auditSink;
    private final ObjectMapper objectMapper;

    public ReadOnlyModeFilter(
            EmergencyModeService emergencyModeService,
            AuditSink auditSink,
            ObjectMapper objectMapper) {
        this.emergencyModeService = emergencyModeService;
        this.auditSink = auditSink;
        this.objectMapper = objectMapper;
    }

    @Override
    protected boolean shouldNotFilter(HttpServletRequest request) {
        String path = request.getRequestURI();
        if (!path.startsWith("/api/v1/") || SAFE_METHODS.contains(request.getMethod())) {
            return true;
        }
        for (String prefix : EXEMPT_PREFIXES) {
            if (path.startsWith(prefix)) {
                return true;
            }
        }
        return false;
    }

    @Override
    protected void doFilterInternal(
            HttpServletRequest request, HttpServletResponse response, FilterChain filterChain)
            throws ServletException, IOException {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        if (context == null
                || !emergencyModeService.readOnlyEffective(context.tenantId(), context.regionId())) {
            filterChain.doFilter(request, response);
            return;
        }
        String requestId = context.requestId() == null || context.requestId().isBlank()
                ? TenantContextFilter.resolveRequestId(request)
                : context.requestId();
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                "control.read_only.blocked",
                request.getMethod() + " " + request.getRequestURI(),
                null,
                null,
                "DENY",
                "READ_ONLY_MODE",
                requestId,
                context.userAgent(),
                Instant.now()));
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("code", "READ_ONLY_MODE");
        body.put("message", "系统处于只读模式，写操作已暂停");
        body.put("details", List.of());
        body.put("traceId", requestId);
        body.put("retryable", true);
        response.setStatus(HttpServletResponse.SC_SERVICE_UNAVAILABLE);
        response.setHeader(HttpHeaders.CACHE_CONTROL, "no-store");
        response.setHeader(HttpHeaders.RETRY_AFTER, "30");
        response.setContentType(MediaType.APPLICATION_JSON_VALUE);
        response.setCharacterEncoding("UTF-8");
        objectMapper.writeValue(response.getWriter(), body);
    }
}
