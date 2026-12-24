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
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * M3-08 独立误报标记闭环 BFF 接口（UC-05）：标记误报、查询复核记录/样例库/改进项。
 * 控制面执行 RBAC 与租户/区域范围校验、写控制面审计；区域数据面负责复核记录、
 * 名单误命中动态解封、样例反馈与改进项落库。
 */
@RestController
@Validated
public class FalsePositiveController {

    private static final Set<String> CATEGORIES = Set.of("RULE", "LIST", "EVIDENCE", "OTHER");
    private static final Set<String> STATUSES = Set.of("OPEN", "IN_PROGRESS", "CLOSED");

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public FalsePositiveController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
    }

    @PostMapping("/api/v1/false-positives")
    public ResponseEntity<?> mark(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) Map<String, Object> request) {
        authorizationService.require(
                context, Permission.FALSE_POSITIVE_WRITE, context.tenantId(), context.regionId());
        if (request == null || request.isEmpty()) {
            return invalid(context, "request", "请求正文不能为空");
        }
        String resultId = normalizeId(request.get("resultId"));
        if (resultId == null) {
            return invalid(context, "resultId", "resultId 长度必须在 1 到 128 之间");
        }
        String reason = text(request.get("reason"));
        if (reason.isEmpty() || reason.length() > 500) {
            return invalid(context, "reason", "reason 长度必须在 1 到 500 之间");
        }
        String category = text(request.get("category")).toUpperCase();
        if (!category.isEmpty() && !CATEGORIES.contains(category)) {
            return invalid(context, "category", "category 必须为 RULE、LIST、EVIDENCE 或 OTHER");
        }
        String listId = normalizeId(request.get("listId"));
        String entryId = normalizeId(request.get("entryId"));
        boolean hasListId = request.get("listId") != null && !text(request.get("listId")).isEmpty();
        boolean hasEntryId = request.get("entryId") != null && !text(request.get("entryId")).isEmpty();
        if (hasListId || hasEntryId) {
            if (listId == null || entryId == null) {
                return invalid(context, "listId", "名单误命中解封必须同时提供有效的 listId 与 entryId");
            }
        }
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("resultId", resultId);
        body.put("reason", reason);
        if (!category.isEmpty()) {
            body.put("category", category);
        }
        if (listId != null && entryId != null) {
            body.put("listId", listId);
            body.put("entryId", entryId);
        }
        Map<String, Object> result = dataPlaneClient.markFalsePositive(
                context, context.tenantId(), context.regionId(), body);
        Map<?, ?> review = nested(result, "review");
        Map<?, ?> improvement = nested(result, "improvement");
        audit(context, "false_positive.marked", "compliance_result:" + resultId,
                "reviewId=" + value(review, "reviewId")
                        + ";category=" + value(review, "category")
                        + ";listUnblockRequested=" + value(review, "listUnblockRequested")
                        + ";listUnblocked=" + value(review, "listUnblocked")
                        + ";sampleId=" + value(review, "sampleId")
                        + ";improvementId=" + value(improvement, "improvementId")
                        + ";alreadyMarked=" + result.get("alreadyMarked"));
        return ResponseEntity.ok(result);
    }

    @GetMapping("/api/v1/false-positives")
    public ResponseEntity<?> listReviews(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) String resultId,
            @RequestParam(required = false) String ruleId,
            @RequestParam(required = false) String category) {
        authorizationService.require(
                context, Permission.FALSE_POSITIVE_READ, context.tenantId(), context.regionId());
        String normalizedCategory = text(category).toUpperCase();
        if (!normalizedCategory.isEmpty() && !CATEGORIES.contains(normalizedCategory)) {
            return invalid(context, "category", "category 必须为 RULE、LIST、EVIDENCE 或 OTHER");
        }
        return ResponseEntity.ok(dataPlaneClient.listFalsePositives(
                context,
                context.tenantId(),
                context.regionId(),
                page,
                pageSize,
                text(resultId),
                text(ruleId),
                normalizedCategory));
    }

    @GetMapping("/api/v1/false-positive-samples")
    public ResponseEntity<?> listSamples(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) String ruleId,
            @RequestParam(required = false) String resultId) {
        authorizationService.require(
                context, Permission.FALSE_POSITIVE_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(dataPlaneClient.listFalsePositiveSamples(
                context,
                context.tenantId(),
                context.regionId(),
                page,
                pageSize,
                text(ruleId),
                text(resultId)));
    }

    @GetMapping("/api/v1/improvement-items")
    public ResponseEntity<?> listImprovements(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) String ruleId,
            @RequestParam(required = false) String status) {
        authorizationService.require(
                context, Permission.FALSE_POSITIVE_READ, context.tenantId(), context.regionId());
        String normalizedStatus = text(status).toUpperCase();
        if (!normalizedStatus.isEmpty() && !STATUSES.contains(normalizedStatus)) {
            return invalid(context, "status", "status 必须为 OPEN、IN_PROGRESS 或 CLOSED");
        }
        return ResponseEntity.ok(dataPlaneClient.listImprovementItems(
                context,
                context.tenantId(),
                context.regionId(),
                page,
                pageSize,
                text(ruleId),
                normalizedStatus));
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

    private static String text(Object value) {
        return value == null ? "" : String.valueOf(value).trim();
    }

    private static String normalizeId(Object value) {
        String text = text(value);
        if (text.isEmpty() || text.length() > 128 || text.contains("/") || text.contains(" ")) {
            return null;
        }
        return text;
    }

    private static Map<?, ?> nested(Map<String, Object> source, String key) {
        Object value = source == null ? null : source.get(key);
        if (value instanceof Map<?, ?> map) {
            return map;
        }
        return Map.of();
    }

    private static String value(Map<?, ?> source, String key) {
        Object value = source == null ? null : source.get(key);
        return value == null ? "" : String.valueOf(value);
    }
}
