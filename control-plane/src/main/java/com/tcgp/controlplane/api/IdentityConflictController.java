package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 跨设备身份冲突待确认队列 BFF 接口（FR-IDN-02、系统设计 §5.3）。
 *
 * <p>查询需 {@code device:read}，确认/忽略需 {@code device:write} 并写
 * {@code identity.conflict.resolve} 审计；冲突值仅返回 L3 掩码。
 */
@RestController
@RequestMapping("/api/v1/identity-conflicts")
@Validated
public class IdentityConflictController {

    private static final Set<String> STATUSES = Set.of("OPEN", "CONFIRMED", "DISMISSED");
    private static final Set<String> DECISIONS = Set.of("CONFIRMED", "DISMISSED");

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public IdentityConflictController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
    }

    @GetMapping
    public ResponseEntity<?> list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(required = false) String status) {
        authorizationService.require(
                context, Permission.DEVICE_READ, context.tenantId(), context.regionId());
        String normalizedStatus = null;
        if (status != null && !status.isBlank()) {
            normalizedStatus = upper(status);
            if (!STATUSES.contains(normalizedStatus)) {
                return invalid(context, "status", "status 必须为 OPEN/CONFIRMED/DISMISSED");
            }
        }
        return ResponseEntity.ok(dataPlaneClient.listIdentityConflicts(
                context, context.tenantId(), context.regionId(), normalizedStatus));
    }

    @PostMapping("/{conflictId}/resolve")
    public ResponseEntity<?> resolve(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String conflictId,
            @RequestBody(required = false) IdentityConflictResolveRequest request) {
        authorizationService.require(
                context, Permission.DEVICE_WRITE, context.tenantId(), context.regionId());
        String normalizedId = conflictId == null ? "" : conflictId.trim();
        try {
            UUID.fromString(normalizedId);
        } catch (IllegalArgumentException ex) {
            return invalid(context, "conflictId", "conflictId 必须为 UUID");
        }
        if (request == null) {
            return invalid(context, "request", "请求正文不能为空");
        }
        String decision = upper(request.decision());
        if (!DECISIONS.contains(decision)) {
            return invalid(context, "decision", "decision 必须为 CONFIRMED/DISMISSED");
        }
        String note = trimToNull(request.note());
        if (note != null && note.codePointCount(0, note.length()) > 512) {
            return invalid(context, "note", "note 不能超过 512 字符");
        }
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("decision", decision);
        if (note != null) {
            body.put("note", note);
        }
        Map<String, Object> result = dataPlaneClient.resolveIdentityConflict(
                context, context.tenantId(), context.regionId(), normalizedId, body);
        audit(context, "identity.conflict.resolve", "identity-conflict:" + normalizedId,
                "conflictId=" + normalizedId
                        + ";decision=" + decision
                        + ";status=" + text(result.get("status"))
                        + ";field=" + text(result.get("field"))
                        + ";deviceIdHash=" + text(result.get("deviceIdHash"))
                        + ";conflictingDeviceIdHash=" + text(result.get("conflictingDeviceIdHash"))
                        + ";note=" + (note == null ? "" : note));
        return ResponseEntity.ok(result);
    }

    private static String upper(String value) {
        return value == null ? "" : value.trim().toUpperCase(Locale.ROOT);
    }

    private static String trimToNull(String value) {
        if (value == null) {
            return null;
        }
        String trimmed = value.trim();
        return trimmed.isEmpty() ? null : trimmed;
    }

    private static String text(Object value) {
        return value == null ? "" : String.valueOf(value);
    }

    private void audit(
            TenantContext context, String action, String resource, String afterState) {
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                resource,
                null,
                afterState,
                "ALLOW",
                "",
                context.requestId(),
                context.userAgent(),
                Instant.now()));
    }

    private static ResponseEntity<ApiError> invalid(
            TenantContext context, String field, String reason) {
        return ResponseEntity.status(422)
                .body(new ApiError(
                        "VAL_422",
                        "请求参数或正文校验失败",
                        List.of(new ApiError.Detail(field, reason)),
                        context.requestId(),
                        false));
    }

    public record IdentityConflictResolveRequest(String decision, String note) {}
}
