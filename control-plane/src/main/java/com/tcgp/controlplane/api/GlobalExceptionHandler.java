package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.bff.BffUpstreamException;
import com.tcgp.controlplane.security.AccessDeniedException;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.servlet.http.HttpServletRequest;
import java.time.Instant;
import java.util.List;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RestControllerAdvice;

/**
 * 将授权失败转换为 403 AUTHZ_403，并先写审计再返回，保证越权可追溯。
 */
@RestControllerAdvice
public class GlobalExceptionHandler {

    private final AuditSink auditSink;

    public GlobalExceptionHandler(AuditSink auditSink) {
        this.auditSink = auditSink;
    }

    @ExceptionHandler(AccessDeniedException.class)
    public ResponseEntity<ApiError> handleAccessDenied(
            AccessDeniedException ex, HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null
                ? context.requestId()
                : headerOrNull(request, "X-Request-Id");

        auditSink.record(new AuditEvent(
                context != null ? context.tenantId() : ex.requestedTenantId(),
                context != null ? context.regionId() : ex.requestedRegionId(),
                context != null ? context.userId() : "unknown",
                context != null ? context.roles() : java.util.Set.of(),
                "access",
                ex.permission().id(),
                null,
                null,
                "DENY",
                ex.reason(),
                requestId,
                context != null
                        ? context.userAgent()
                        : request.getHeader(HttpHeaders.USER_AGENT),
                Instant.now()));

        ApiError error = new ApiError(
                "AUTHZ_403",
                "无权限或越域访问",
                java.util.List.of(
                        "permission=" + ex.permission().id(),
                        "tenantId=" + ex.requestedTenantId(),
                        "regionId=" + ex.requestedRegionId(),
                        "reason=" + ex.reason()),
                requestId,
                false,
                Instant.now());
        return ResponseEntity.status(HttpStatus.FORBIDDEN).body(error);
    }

    @ExceptionHandler(BffUpstreamException.class)
    public ResponseEntity<ApiError> handleUpstream(
            BffUpstreamException ex, HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null
                ? context.requestId()
                : headerOrNull(request, "X-Request-Id");
        ApiError error = new ApiError(
                ex.code(),
                ex.getMessage(),
                List.of(),
                requestId,
                true,
                Instant.now());
        return ResponseEntity.status(ex.status()).body(error);
    }

    private static String headerOrNull(HttpServletRequest request, String name) {
        String value = request.getHeader(name);
        if (value == null || value.isBlank()) {
            return null;
        }
        return value.trim();
    }
}
