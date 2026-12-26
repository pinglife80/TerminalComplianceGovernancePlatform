package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.bff.BffUpstreamException;
import com.tcgp.controlplane.rule.RuleConflictException;
import com.tcgp.controlplane.security.AccessDeniedException;
import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.security.TenantContextFilter;
import com.tcgp.controlplane.security.breakglass.BreakGlassException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.validation.ConstraintViolationException;
import java.time.Instant;
import java.util.List;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.http.converter.HttpMessageNotReadableException;
import org.springframework.web.bind.MissingRequestHeaderException;
import org.springframework.web.bind.MissingServletRequestParameterException;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RestControllerAdvice;
import org.springframework.web.method.annotation.HandlerMethodValidationException;
import org.springframework.web.method.annotation.MethodArgumentTypeMismatchException;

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
                ex.requestedDeviceGroup() == null ? null : "deviceGroup=" + ex.requestedDeviceGroup(),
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
                List.of(
                        new ApiError.Detail("permission", ex.permission().id()),
                        new ApiError.Detail("tenantId", String.valueOf(ex.requestedTenantId())),
                        new ApiError.Detail("regionId", String.valueOf(ex.requestedRegionId())),
                        new ApiError.Detail(
                                "deviceGroup",
                                ex.requestedDeviceGroup() == null ? "" : ex.requestedDeviceGroup()),
                        new ApiError.Detail("reason", ex.reason())),
                requestId,
                false);
        // 即使客户端仅声明 Accept: text/event-stream（如门户 SSE），授权失败也必须返回 JSON 403。
        return ResponseEntity.status(HttpStatus.FORBIDDEN)
                .contentType(MediaType.APPLICATION_JSON)
                .body(error);
    }

    @ExceptionHandler(BreakGlassException.class)
    public ResponseEntity<ApiError> handleBreakGlass(
            BreakGlassException ex, HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null
                ? context.requestId()
                : headerOrNull(request, "X-Request-Id");
        if (requestId == null) {
            requestId = TenantContextFilter.resolveRequestId(request);
        }
        ApiError error = new ApiError(
                ex.code(),
                ex.getMessage(),
                List.of(new ApiError.Detail(ex.field(), ex.reason())),
                requestId,
                ex.status().is5xxServerError());
        return ResponseEntity.status(ex.status())
                .cacheControl(org.springframework.http.CacheControl.noStore())
                .body(error);
    }

    @ExceptionHandler(RuleConflictException.class)
    public ResponseEntity<ApiError> handleRuleConflict(
            RuleConflictException ex, HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.CONFLICT)
                .body(ApiError.of("CONFLICT_409", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.audit.AuditAnchorConflictException.class)
    public ResponseEntity<ApiError> handleAnchorConflict(
            com.tcgp.controlplane.audit.AuditAnchorConflictException ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.CONFLICT)
                .body(ApiError.of("CONFLICT_409", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.report.ReportNotFoundException.class)
    public ResponseEntity<ApiError> handleReportNotFound(
            com.tcgp.controlplane.report.ReportNotFoundException ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.NOT_FOUND)
                .body(ApiError.of("RES_404", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.node.NodeNotFoundException.class)
    public ResponseEntity<ApiError> handleNodeNotFound(
            com.tcgp.controlplane.node.NodeNotFoundException ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.NOT_FOUND)
                .body(ApiError.of("RES_404", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.node.NodeConflictException.class)
    public ResponseEntity<ApiError> handleNodeConflict(
            com.tcgp.controlplane.node.NodeConflictException ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.CONFLICT)
                .body(ApiError.of("CONFLICT_409", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.governance.GovernanceConflictException.class)
    public ResponseEntity<ApiError> handleGovernanceConflict(
            com.tcgp.controlplane.governance.GovernanceConflictException ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.CONFLICT)
                .body(ApiError.of("CONFLICT_409", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.configversion.ConfigVersionConflictException.class)
    public ResponseEntity<ApiError> handleConfigVersionConflict(
            com.tcgp.controlplane.configversion.ConfigVersionConflictException ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.CONFLICT)
                .body(ApiError.of("CONFLICT_409", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.configversion.ConfigVersionNotFoundException.class)
    public ResponseEntity<ApiError> handleConfigVersionNotFound(
            com.tcgp.controlplane.configversion.ConfigVersionNotFoundException ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.NOT_FOUND)
                .body(ApiError.of("RES_404", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.node.NodeAuthException.class)
    public ResponseEntity<ApiError> handleNodeAuth(
            com.tcgp.controlplane.node.NodeAuthException ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId()
                : TenantContextFilter.resolveRequestId(request);
        return ResponseEntity.status(HttpStatus.UNAUTHORIZED)
                .cacheControl(org.springframework.http.CacheControl.noStore())
                .body(ApiError.of("AUTH_401", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.control.EmergencyStopNotFoundException.class)
    public ResponseEntity<ApiError> handleEmergencyStopNotFound(
            com.tcgp.controlplane.control.EmergencyStopNotFoundException ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.NOT_FOUND)
                .body(ApiError.of("RES_404", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.control.EmergencyModeNotFoundException.class)
    public ResponseEntity<ApiError> handleEmergencyModeNotFound(
            com.tcgp.controlplane.control.EmergencyModeNotFoundException ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.NOT_FOUND)
                .body(ApiError.of("RES_404", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.security.apikey.ApiKeyNotFoundException.class)
    public ResponseEntity<ApiError> handleApiKeyNotFound(
            com.tcgp.controlplane.security.apikey.ApiKeyNotFoundException ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.NOT_FOUND)
                .body(ApiError.of("RES_404", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.policy.PolicyNotFoundException.class)
    public ResponseEntity<ApiError> handlePolicyNotFound(
            com.tcgp.controlplane.policy.PolicyNotFoundException ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.NOT_FOUND)
                .body(ApiError.of("RES_404", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.security.apikey.ApiKeyConflictException.class)
    public ResponseEntity<ApiError> handleApiKeyConflict(
            com.tcgp.controlplane.security.apikey.ApiKeyConflictException ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.CONFLICT)
                .body(ApiError.of("CONFLICT_409", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(BffUpstreamException.class)
    public ResponseEntity<ApiError> handleUpstream(
            BffUpstreamException ex, HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null
                ? context.requestId()
                : headerOrNull(request, "X-Request-Id");
        if (context != null && ex.status() == HttpStatus.FORBIDDEN) {
            // 数据面拒绝跨设备组/越域访问时，控制面同样写 DENY 审计（FR-GOV-01）。
            auditSink.record(new AuditEvent(
                    context.tenantId(),
                    context.regionId(),
                    context.userId(),
                    context.roles(),
                    "access",
                    "deviceGroup",
                    null,
                    "allowedGroups=" + String.join(",", context.restrictedDeviceGroups())
                            + ";path=" + request.getRequestURI(),
                    "DENY",
                    "DEVICE_GROUP_DENIED",
                    requestId,
                    context.userAgent(),
                    Instant.now()));
        }
        ApiError error = ApiError.of(
                ex.code(),
                ex.getMessage(),
                requestId,
                ex.status() == HttpStatus.SERVICE_UNAVAILABLE || ex.status() == HttpStatus.GATEWAY_TIMEOUT);
        return ResponseEntity.status(ex.status()).body(error);
    }

    @ExceptionHandler({
            MethodArgumentTypeMismatchException.class,
            MissingServletRequestParameterException.class,
            MissingRequestHeaderException.class,
            HttpMessageNotReadableException.class,
            ConstraintViolationException.class,
            HandlerMethodValidationException.class,
            IllegalArgumentException.class
    })
    public ResponseEntity<ApiError> handleInvalidArgument(
            Exception ex, HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null
                ? context.requestId()
                : headerOrNull(request, "X-Request-Id");
        String field = ex instanceof MethodArgumentTypeMismatchException mismatch
                ? mismatch.getName()
                : "request";
        ApiError error = new ApiError(
                "VAL_422",
                "请求参数或正文校验失败",
                List.of(new ApiError.Detail(field, "格式、必填项或取值范围不符合契约")),
                requestId,
                false);
        return ResponseEntity.status(422).body(error);
    }

    @ExceptionHandler(com.tcgp.controlplane.compliance.ComplianceExceptions.NotFound.class)
    public ResponseEntity<ApiError> handleComplianceNotFound(
            com.tcgp.controlplane.compliance.ComplianceExceptions.NotFound ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.NOT_FOUND)
                .body(ApiError.of("RES_404", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.compliance.ComplianceExceptions.Conflict.class)
    public ResponseEntity<ApiError> handleComplianceConflict(
            com.tcgp.controlplane.compliance.ComplianceExceptions.Conflict ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.CONFLICT)
                .body(ApiError.of("CONFLICT_409", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.compliance.ComplianceExceptions.Validation.class)
    public ResponseEntity<ApiError> handleComplianceValidation(
            com.tcgp.controlplane.compliance.ComplianceExceptions.Validation ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(422)
                .body(new ApiError("VAL_422", ex.getMessage(), ex.details(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.model.ModelGovernanceExceptions.NotFound.class)
    public ResponseEntity<ApiError> handleModelNotFound(
            com.tcgp.controlplane.model.ModelGovernanceExceptions.NotFound ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.NOT_FOUND)
                .body(ApiError.of("RES_404", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.model.ModelGovernanceExceptions.Conflict.class)
    public ResponseEntity<ApiError> handleModelConflict(
            com.tcgp.controlplane.model.ModelGovernanceExceptions.Conflict ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.CONFLICT)
                .body(ApiError.of("CONFLICT_409", ex.getMessage(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.model.ModelGovernanceExceptions.Validation.class)
    public ResponseEntity<ApiError> handleModelValidation(
            com.tcgp.controlplane.model.ModelGovernanceExceptions.Validation ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(422)
                .body(new ApiError("VAL_422", ex.getMessage(), ex.details(), requestId, false));
    }

    @ExceptionHandler(com.tcgp.controlplane.slo.SloExceptions.ReleaseFrozenException.class)
    public ResponseEntity<ApiError> handleReleaseFrozen(
            com.tcgp.controlplane.slo.SloExceptions.ReleaseFrozenException ex,
            HttpServletRequest request) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String requestId = context != null ? context.requestId() : headerOrNull(request, "X-Request-Id");
        return ResponseEntity.status(HttpStatus.CONFLICT)
                .body(new ApiError(
                        "RELEASE_FROZEN",
                        ex.getMessage(),
                        List.of(
                                new ApiError.Detail("releaseType", ex.releaseType()),
                                new ApiError.Detail("source", String.valueOf(ex.source())),
                                new ApiError.Detail("triggerSlo", String.valueOf(ex.triggerSlo())),
                                new ApiError.Detail(
                                        "emergencyHeader",
                                        "紧急发布需 ADMIN + X-Emergency-Release: true + X-Change-Ticket")),
                        requestId,
                        false));
    }

    private static String headerOrNull(HttpServletRequest request, String name) {
        String value = request.getHeader(name);
        if (value == null || value.isBlank()) {
            return null;
        }
        return value.trim();
    }
}
