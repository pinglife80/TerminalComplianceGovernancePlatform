package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * 区域自治与对账 BFF 接口：代理数据面自治状态、触发对账与冲突人工确认，
 * 执行 RBAC 与租户/区域范围校验并写入控制面审计（M3-02、NFR-AVL-02）。
 */
@RestController
@RequestMapping("/api/v1/regions/{regionId}/autonomy")
@Validated
public class RegionAutonomyController {

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public RegionAutonomyController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
    }

    @GetMapping("/status")
    public ResponseEntity<?> status(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable UUID regionId) {
        authorizationService.require(
                context, Permission.RULE_READ, context.tenantId(), regionId);
        return ResponseEntity.ok(dataPlaneClient.getAutonomyStatus(
                context, context.tenantId(), regionId));
    }

    @GetMapping(value = "/diff", produces = "text/csv")
    public ResponseEntity<String> exportDiff(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable UUID regionId) {
        authorizationService.require(
                context, Permission.RULE_READ, context.tenantId(), regionId);
        String csv = dataPlaneClient.exportAutonomyDiff(
                context, context.tenantId(), regionId);
        audit(context, "autonomy.diff.export", "region:" + regionId, "exported=true");
        return ResponseEntity.ok()
                .contentType(new MediaType("text", "csv", StandardCharsets.UTF_8))
                .header(HttpHeaders.CONTENT_DISPOSITION, "attachment; filename=\"autonomy-diff.csv\"")
                .body(csv == null ? "" : csv);
    }

    @PostMapping("/reconcile")
    public ResponseEntity<?> reconcile(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable UUID regionId) {
        authorizationService.require(
                context, Permission.RULE_WRITE, context.tenantId(), regionId);
        Map<String, Object> report = dataPlaneClient.reconcileAutonomy(
                context, context.tenantId(), regionId);
        audit(context, "autonomy.reconcile", "region:" + regionId,
                "state=" + stringValue(report.get("state"))
                        + ";cachedVersion=" + stringValue(report.get("cachedVersion"))
                        + ";consecutiveFailures=" + stringValue(report.get("consecutiveFailures")));
        return ResponseEntity.ok(report);
    }

    @PostMapping("/conflicts/{ruleId}:confirm")
    public ResponseEntity<?> confirmConflict(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable UUID regionId,
            @PathVariable String ruleId) {
        authorizationService.require(
                context, Permission.RULE_WRITE, context.tenantId(), regionId);
        String normalizedRuleId = normalizeRuleId(ruleId);
        if (normalizedRuleId == null) {
            return invalid(context, "ruleId", "ruleId 长度必须在 1 到 128 之间");
        }
        Map<String, Object> confirmed = dataPlaneClient.confirmAutonomyConflict(
                context, context.tenantId(), regionId, normalizedRuleId);
        audit(context, "autonomy.conflict.confirm", "rule:" + normalizedRuleId,
                "status=" + stringValue(confirmed.get("status")));
        return ResponseEntity.ok(confirmed);
    }

    private void audit(TenantContext context, String action, String resource, String afterState) {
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

    private static String normalizeRuleId(String ruleId) {
        String normalized = ruleId == null ? "" : ruleId.trim();
        if (normalized.isEmpty()
                || normalized.length() > 128
                || normalized.contains("/")
                || normalized.contains(" ")) {
            return null;
        }
        return normalized;
    }

    private static String stringValue(Object value) {
        return value == null ? "" : String.valueOf(value);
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
}
