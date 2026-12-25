package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Duration;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.regex.Pattern;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RestController;

/**
 * 告警静默/维护窗口 BFF（FR-ALT-03、系统设计 §5.8）：
 * 窗口内保留告警与事件、延迟通知到窗口结束补发；读需 alert:read，写需 alert:write，
 * 创建/删除写控制面审计，写请求由幂等过滤器要求 Idempotency-Key。
 */
@RestController
@Validated
public class AlertMaintenanceWindowController {

    private static final Pattern WINDOW_ID_PATTERN = Pattern.compile("^[A-Za-z0-9_-]{1,64}$");
    private static final Duration MAX_WINDOW_SPAN = Duration.ofDays(30);

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public AlertMaintenanceWindowController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
    }

    @GetMapping("/api/v1/alert-maintenance-windows")
    public ResponseEntity<Map<String, Object>> list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.ALERT_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(dataPlaneClient.listAlertMaintenanceWindows(
                context, context.tenantId(), context.regionId()));
    }

    @PostMapping("/api/v1/alert-maintenance-windows")
    public ResponseEntity<Map<String, Object>> create(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) MaintenanceWindowRequest request) {
        authorizationService.require(
                context, Permission.ALERT_WRITE, context.tenantId(), context.regionId());
        Map<String, Object> body = buildCreateBody(request);
        Map<String, Object> created = dataPlaneClient.createAlertMaintenanceWindow(
                context, context.tenantId(), context.regionId(), body);
        String windowID = String.valueOf(created.get("windowId"));
        audit(context, "alert.maintenance_window.create", windowID,
                "name=" + created.get("name")
                        + ";startsAt=" + created.get("startsAt")
                        + ";endsAt=" + created.get("endsAt")
                        + ";sources=" + sizeOf(created.get("sources"))
                        + ";levels=" + sizeOf(created.get("levels"))
                        + ";kinds=" + sizeOf(created.get("kinds")));
        return ResponseEntity.status(HttpStatus.CREATED).body(created);
    }

    @DeleteMapping("/api/v1/alert-maintenance-windows/{windowId}")
    public ResponseEntity<Map<String, Object>> delete(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String windowId) {
        authorizationService.require(
                context, Permission.ALERT_WRITE, context.tenantId(), context.regionId());
        String normalized = windowId == null ? "" : windowId.trim();
        if (!WINDOW_ID_PATTERN.matcher(normalized).matches()) {
            throw new IllegalArgumentException("windowId 仅允许字母、数字、下划线、连字符（1-64 字符）");
        }
        Map<String, Object> result = dataPlaneClient.deleteAlertMaintenanceWindow(
                context, context.tenantId(), context.regionId(), normalized);
        audit(context, "alert.maintenance_window.delete", normalized, "deleted=true");
        return ResponseEntity.ok(result);
    }

    private static Map<String, Object> buildCreateBody(MaintenanceWindowRequest request) {
        if (request == null) {
            throw new IllegalArgumentException("请求正文不能为空");
        }
        String name = request.name() == null ? "" : request.name().trim();
        if (name.isEmpty() || name.length() > 128) {
            throw new IllegalArgumentException("name 长度必须在 1 到 128 之间");
        }
        if (request.startsAt() == null || request.endsAt() == null) {
            throw new IllegalArgumentException("startsAt 与 endsAt 必填");
        }
        if (!request.endsAt().isAfter(request.startsAt())) {
            throw new IllegalArgumentException("endsAt 必须晚于 startsAt");
        }
        if (Duration.between(request.startsAt(), request.endsAt()).compareTo(MAX_WINDOW_SPAN) > 0) {
            throw new IllegalArgumentException("维护窗口时间跨度不能超过 30 天");
        }
        String note = request.note() == null ? "" : request.note().trim();
        if (note.length() > 500) {
            throw new IllegalArgumentException("note 不能超过 500 字符");
        }
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("name", name);
        body.put("startsAt", request.startsAt().toString());
        body.put("endsAt", request.endsAt().toString());
        if (request.sources() != null && !request.sources().isEmpty()) {
            if (request.sources().size() > 16) {
                throw new IllegalArgumentException("sources 不能超过 16 项");
            }
            body.put("sources", request.sources());
        }
        if (request.levels() != null && !request.levels().isEmpty()) {
            if (request.levels().size() > 4) {
                throw new IllegalArgumentException("levels 不能超过 4 项");
            }
            body.put("levels", request.levels());
        }
        if (request.kinds() != null && !request.kinds().isEmpty()) {
            if (request.kinds().size() > 32) {
                throw new IllegalArgumentException("kinds 不能超过 32 项");
            }
            body.put("kinds", request.kinds());
        }
        if (!note.isEmpty()) {
            body.put("note", note);
        }
        return body;
    }

    private void audit(
            TenantContext context, String action, String windowId, String afterState) {
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                "alert-maintenance-window:" + windowId,
                null,
                afterState,
                "ALLOW",
                "",
                context.requestId(),
                context.userAgent(),
                Instant.now()));
    }

    private static int sizeOf(Object value) {
        if (value instanceof List<?> list) {
            return list.size();
        }
        return 0;
    }

    public record MaintenanceWindowRequest(
            String name,
            Instant startsAt,
            Instant endsAt,
            List<String> sources,
            List<String> levels,
            List<String> kinds,
            String note) {}
}
