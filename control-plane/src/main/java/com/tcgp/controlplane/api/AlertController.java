package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import java.time.Instant;
import java.util.List;
import java.util.Locale;
import java.util.Set;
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
 * 门户告警生命周期 BFF 接口：代理区域数据面告警查询与状态流转，
 * 执行 RBAC、参数校验、幂等键与控制面审计（系统设计 §5.8，FR-ALT-01/02）。
 */
@RestController
@RequestMapping("/api/v1/alerts")
@Validated
public class AlertController {

    private static final Set<String> STATES = Set.of("NEW", "ACKNOWLEDGED", "ESCALATED", "RESOLVED", "CLOSED");
    private static final Set<String> LEVELS = Set.of("LOW", "MEDIUM", "HIGH", "CRITICAL");
    private static final Set<String> SOURCES = Set.of(
            "ENFORCEMENT", "RECONCILIATION", "DELIVERY", "CERTIFICATE",
            "CAPACITY", "INGEST", "AUDIT", "PLATFORM");

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public AlertController(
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
            @RequestParam(required = false) String state,
            @RequestParam(required = false) String level,
            @RequestParam(required = false) String source,
            @RequestParam(required = false) String deviceGroup,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize) {
        String normalizedDeviceGroup = authorizationService.normalizeDeviceGroupFilter(deviceGroup);
        authorizationService.require(
                context,
                Permission.ALERT_READ,
                context.tenantId(),
                context.regionId(),
                normalizedDeviceGroup);
        String normalizedState = normalizeFilter(state, STATES, "state");
        String normalizedLevel = normalizeFilter(level, LEVELS, "level");
        String normalizedSource = normalizeFilter(source, SOURCES, "source");
        if (normalizedState == null || normalizedLevel == null || normalizedSource == null) {
            String field = normalizedState == null ? "state" : normalizedLevel == null ? "level" : "source";
            return invalid(context, field, field + " 取值非法");
        }
        return ResponseEntity.ok(PageResponse.from(normalizedDeviceGroup == null
                ? dataPlaneClient.listAlerts(
                        context,
                        context.tenantId(),
                        context.regionId(),
                        page,
                        pageSize,
                        normalizedState,
                        normalizedLevel,
                        normalizedSource)
                : dataPlaneClient.listAlerts(
                        context,
                        context.tenantId(),
                        context.regionId(),
                        page,
                        pageSize,
                        normalizedState,
                        normalizedLevel,
                        normalizedSource,
                        normalizedDeviceGroup)));
    }

    @GetMapping("/{alertId}")
    public ResponseEntity<?> detail(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String alertId) {
        authorizationService.require(
                context, Permission.ALERT_READ, context.tenantId(), context.regionId());
        String normalizedAlertId = normalizeAlertId(alertId);
        if (normalizedAlertId == null) {
            return invalid(context, "alertId", "alertId 长度必须在 1 到 128 之间");
        }
        DataPlaneClient.AlertItem alert = dataPlaneClient.getAlert(
                context, context.tenantId(), context.regionId(), normalizedAlertId);
        authorizationService.requireDeviceGroupAccess(
                context,
                Permission.ALERT_READ,
                context.tenantId(),
                context.regionId(),
                alert.deviceGroup());
        return ResponseEntity.ok(alert);
    }

    @PostMapping("/{alertId}:ack")
    public ResponseEntity<?> ack(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String alertId,
            @RequestBody(required = false) AlertActionRequest request) {
        return transition(context, alertId, "ack", request);
    }

    @PostMapping("/{alertId}:escalate")
    public ResponseEntity<?> escalate(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String alertId,
            @RequestBody(required = false) AlertActionRequest request) {
        return transition(context, alertId, "escalate", request);
    }

    @PostMapping("/{alertId}:resolve")
    public ResponseEntity<?> resolve(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String alertId,
            @RequestBody(required = false) AlertActionRequest request) {
        return transition(context, alertId, "resolve", request);
    }

    @PostMapping("/{alertId}:close")
    public ResponseEntity<?> close(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String alertId,
            @RequestBody(required = false) AlertActionRequest request) {
        return transition(context, alertId, "close", request);
    }

    private ResponseEntity<?> transition(
            TenantContext context,
            String alertId,
            String action,
            AlertActionRequest request) {
        authorizationService.require(
                context, Permission.ALERT_WRITE, context.tenantId(), context.regionId());
        String normalizedAlertId = normalizeAlertId(alertId);
        if (normalizedAlertId == null) {
            return invalid(context, "alertId", "alertId 长度必须在 1 到 128 之间");
        }
        if (request == null || request.note() == null || request.note().trim().isEmpty()) {
            return invalid(context, "note", "note 不能为空");
        }
        String note = request.note().trim();
        if (note.length() > 500) {
            return invalid(context, "note", "note 不能超过 500 字符");
        }
        DataPlaneClient.AlertItem alert = dataPlaneClient.transitionAlert(
                context, context.tenantId(), context.regionId(), normalizedAlertId, action, note);
        authorizationService.requireDeviceGroupAccess(
                context,
                Permission.ALERT_WRITE,
                context.tenantId(),
                context.regionId(),
                alert.deviceGroup());
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                "alert." + action,
                "alert:" + normalizedAlertId,
                null,
                "state=" + alert.state() + ";version=" + alert.version(),
                "ALLOW",
                "note=" + note,
                context.requestId(),
                context.userAgent(),
                Instant.now()));
        return ResponseEntity.ok(alert);
    }

    private static String normalizeFilter(String raw, Set<String> allowed, String field) {
        if (raw == null || raw.trim().isEmpty()) {
            return "";
        }
        String normalized = raw.trim().toUpperCase(Locale.ROOT);
        return allowed.contains(normalized) ? normalized : null;
    }

    private static String normalizeAlertId(String alertId) {
        String normalized = alertId == null ? "" : alertId.trim();
        if (normalized.isEmpty() || normalized.length() > 128 || normalized.contains("/")) {
            return null;
        }
        return normalized;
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

    public record AlertActionRequest(String note) {}
}
