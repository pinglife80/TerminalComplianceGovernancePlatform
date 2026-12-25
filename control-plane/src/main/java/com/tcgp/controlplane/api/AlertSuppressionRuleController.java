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
import java.util.Locale;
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
 * 告警可配置抑制规则 BFF（FR-ALT-03、系统设计 §5.8）：
 * 按设备/规则/动作维度抑制通知，告警记录与审计仍保留；读需 alert:read，写需 alert:write，
 * 创建/删除写控制面审计，写请求由幂等过滤器要求 Idempotency-Key。
 */
@RestController
@Validated
public class AlertSuppressionRuleController {

    private static final Pattern ID_PATTERN = Pattern.compile("^[A-Za-z0-9_-]{1,64}$");
    private static final Pattern DEVICE_HASH_PATTERN = Pattern.compile("^[0-9a-f]{64}$");
    private static final Pattern RULE_ID_PATTERN = Pattern.compile("^[A-Za-z0-9_.:-]{1,128}$");
    private static final Pattern ACTION_TYPE_PATTERN = Pattern.compile("^[A-Za-z0-9_.:-]{1,64}$");
    private static final Duration MAX_WINDOW_SPAN = Duration.ofDays(30);

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public AlertSuppressionRuleController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
    }

    @GetMapping("/api/v1/alert-suppression-rules")
    public ResponseEntity<Map<String, Object>> list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.ALERT_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(dataPlaneClient.listAlertSuppressionRules(
                context, context.tenantId(), context.regionId()));
    }

    @PostMapping("/api/v1/alert-suppression-rules")
    public ResponseEntity<Map<String, Object>> create(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) SuppressionRuleRequest request) {
        authorizationService.require(
                context, Permission.ALERT_WRITE, context.tenantId(), context.regionId());
        Map<String, Object> body = buildCreateBody(request);
        Map<String, Object> created = dataPlaneClient.createAlertSuppressionRule(
                context, context.tenantId(), context.regionId(), body);
        String suppressionId = String.valueOf(created.get("suppressionId"));
        audit(context, "alert.suppression_rule.create", suppressionId,
                "name=" + created.get("name")
                        + ";deviceDimension=" + body.containsKey("deviceIdHash")
                        + ";ruleId=" + created.get("ruleId")
                        + ";actionType=" + created.get("actionType")
                        + ";enabled=" + created.get("enabled"));
        return ResponseEntity.status(HttpStatus.CREATED).body(created);
    }

    @DeleteMapping("/api/v1/alert-suppression-rules/{suppressionId}")
    public ResponseEntity<Map<String, Object>> delete(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String suppressionId) {
        authorizationService.require(
                context, Permission.ALERT_WRITE, context.tenantId(), context.regionId());
        String normalized = suppressionId == null ? "" : suppressionId.trim();
        if (!ID_PATTERN.matcher(normalized).matches()) {
            throw new IllegalArgumentException("suppressionId 仅允许字母、数字、下划线、连字符（1-64 字符）");
        }
        Map<String, Object> result = dataPlaneClient.deleteAlertSuppressionRule(
                context, context.tenantId(), context.regionId(), normalized);
        audit(context, "alert.suppression_rule.delete", normalized, "deleted=true");
        return ResponseEntity.ok(result);
    }

    private static Map<String, Object> buildCreateBody(SuppressionRuleRequest request) {
        if (request == null) {
            throw new IllegalArgumentException("请求正文不能为空");
        }
        String name = trim(request.name());
        if (name.isEmpty() || name.length() > 128) {
            throw new IllegalArgumentException("name 长度必须在 1 到 128 之间");
        }
        String deviceIdHash = trim(request.deviceIdHash()).toLowerCase(Locale.ROOT);
        if (!deviceIdHash.isEmpty() && !DEVICE_HASH_PATTERN.matcher(deviceIdHash).matches()) {
            throw new IllegalArgumentException("deviceIdHash 必须为 64 位小写十六进制");
        }
        String ruleId = trim(request.ruleId());
        if (!ruleId.isEmpty() && !RULE_ID_PATTERN.matcher(ruleId).matches()) {
            throw new IllegalArgumentException("ruleId 格式非法");
        }
        String actionType = trim(request.actionType()).toUpperCase(Locale.ROOT);
        if (!actionType.isEmpty() && !ACTION_TYPE_PATTERN.matcher(actionType).matches()) {
            throw new IllegalArgumentException("actionType 格式非法");
        }
        if (deviceIdHash.isEmpty() && ruleId.isEmpty() && actionType.isEmpty()) {
            throw new IllegalArgumentException("至少需要提供 deviceIdHash、ruleId 或 actionType 之一");
        }
        if ((request.startsAt() == null) != (request.endsAt() == null)) {
            throw new IllegalArgumentException("startsAt 与 endsAt 必须同时提供或同时省略");
        }
        if (request.startsAt() != null && request.endsAt() != null) {
            if (!request.endsAt().isAfter(request.startsAt())) {
                throw new IllegalArgumentException("endsAt 必须晚于 startsAt");
            }
            if (Duration.between(request.startsAt(), request.endsAt()).compareTo(MAX_WINDOW_SPAN) > 0) {
                throw new IllegalArgumentException("抑制规则时间跨度不能超过 30 天");
            }
        }
        String note = trim(request.note());
        if (note.length() > 500) {
            throw new IllegalArgumentException("note 不能超过 500 字符");
        }
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("name", name);
        if (!deviceIdHash.isEmpty()) {
            body.put("deviceIdHash", deviceIdHash);
        }
        if (!ruleId.isEmpty()) {
            body.put("ruleId", ruleId);
        }
        if (!actionType.isEmpty()) {
            body.put("actionType", actionType);
        }
        if (request.enabled() != null) {
            body.put("enabled", request.enabled());
        }
        if (request.startsAt() != null && request.endsAt() != null) {
            body.put("startsAt", request.startsAt().toString());
            body.put("endsAt", request.endsAt().toString());
        }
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

    private static String trim(String value) {
        return value == null ? "" : value.trim();
    }

    private void audit(
            TenantContext context, String action, String suppressionId, String afterState) {
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                "alert-suppression-rule:" + suppressionId,
                null,
                afterState,
                "ALLOW",
                "",
                context.requestId(),
                context.userAgent(),
                Instant.now()));
    }

    public record SuppressionRuleRequest(
            String name,
            String deviceIdHash,
            String ruleId,
            String actionType,
            List<String> sources,
            List<String> levels,
            List<String> kinds,
            Boolean enabled,
            Instant startsAt,
            Instant endsAt,
            String note) {}
}
