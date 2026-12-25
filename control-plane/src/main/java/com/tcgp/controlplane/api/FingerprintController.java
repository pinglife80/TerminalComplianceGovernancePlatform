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
import java.util.regex.Pattern;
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
 * 设备指纹库运营、误识别复核与准确率统计 BFF 接口（FR-IDN-03/05、系统设计 §5.3）。
 *
 * <p>读取需 {@code device:read}，新增/更新指纹与复核处理需 {@code device:write}；
 * 写操作记录 {@code fingerprint.upsert/fingerprint.review.resolve} 审计。
 */
@RestController
@RequestMapping("/api/v1")
@Validated
public class FingerprintController {

    private static final Pattern FINGERPRINT_ID_PATTERN = Pattern.compile("^fp-[0-9a-f]{16}$");
    private static final Pattern UUID_PATTERN =
            Pattern.compile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$");
    private static final Set<String> SIGNAL_TYPES =
            Set.of("UA", "JA3", "DHCP_OPTION55", "SNMP_DESC");
    private static final Set<String> MATCH_TYPES = Set.of("EXACT", "PREFIX", "CONTAINS");
    private static final Set<String> REVIEW_STATUSES =
            Set.of("OPEN", "CONFIRMED", "CORRECTED", "DISMISSED");

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public FingerprintController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
    }

    @GetMapping("/fingerprints")
    public ResponseEntity<?> list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.DEVICE_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(dataPlaneClient.listFingerprints(
                context, context.tenantId(), context.regionId()));
    }

    @PostMapping("/fingerprints")
    public ResponseEntity<?> upsert(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) FingerprintRuleRequest request) {
        authorizationService.require(
                context, Permission.DEVICE_WRITE, context.tenantId(), context.regionId());
        if (request == null) {
            return invalid(context, "request", "请求正文不能为空");
        }
        String fingerprintId = trimToNull(request.fingerprintId());
        if (fingerprintId != null && !FINGERPRINT_ID_PATTERN.matcher(fingerprintId).matches()) {
            return invalid(context, "fingerprintId", "fingerprintId 必须为 fp- 前缀的 16 位小写十六进制");
        }
        String name = trimToNull(request.name());
        if (name == null || name.length() > 128) {
            return invalid(context, "name", "name 必填且不能超过 128 字符");
        }
        String signalType = upper(request.signalType());
        if (!SIGNAL_TYPES.contains(signalType)) {
            return invalid(context, "signalType", "signalType 必须为 UA/JA3/DHCP_OPTION55/SNMP_DESC");
        }
        String matchType = upper(request.matchType());
        if (!MATCH_TYPES.contains(matchType)) {
            return invalid(context, "matchType", "matchType 必须为 EXACT/PREFIX/CONTAINS");
        }
        String pattern = trimToNull(request.pattern());
        if (pattern == null || pattern.length() > 256) {
            return invalid(context, "pattern", "pattern 必填且不能超过 256 字符");
        }
        String deviceType = trimToNull(request.deviceType());
        if (deviceType == null || deviceType.length() > 64) {
            return invalid(context, "deviceType", "deviceType 必填且不能超过 64 字符");
        }
        String vendor = trimToNull(request.vendor());
        String model = trimToNull(request.model());
        String osType = trimToNull(request.osType());
        if ((vendor != null && vendor.length() > 64)
                || (model != null && model.length() > 64)
                || (osType != null && osType.length() > 64)) {
            return invalid(context, "vendor", "vendor/model/osType 不能超过 64 字符");
        }
        if (request.confidence() == null
                || request.confidence().isNaN()
                || request.confidence() < 0
                || request.confidence() > 1) {
            return invalid(context, "confidence", "confidence 必填且取值 0 到 1");
        }
        int priority = request.priority() == null ? 50 : request.priority();
        if (priority < 0 || priority > 1000) {
            return invalid(context, "priority", "priority 取值 0 到 1000");
        }
        Map<String, Object> body = new LinkedHashMap<>();
        if (fingerprintId != null) {
            body.put("fingerprintId", fingerprintId);
        }
        body.put("name", name);
        body.put("signalType", signalType);
        body.put("matchType", matchType);
        body.put("pattern", pattern);
        body.put("deviceType", deviceType);
        if (vendor != null) {
            body.put("vendor", vendor);
        }
        if (model != null) {
            body.put("model", model);
        }
        if (osType != null) {
            body.put("osType", osType);
        }
        body.put("confidence", request.confidence());
        body.put("priority", priority);
        if (request.enabled() != null) {
            body.put("enabled", request.enabled());
        }
        Map<String, Object> result = dataPlaneClient.upsertFingerprint(
                context, context.tenantId(), context.regionId(), body);
        String savedId = text(result.get("fingerprintId"));
        audit(context, "fingerprint.upsert", "fingerprint:" + savedId,
                "fingerprintId=" + savedId
                        + ";name=" + text(result.get("name"))
                        + ";signalType=" + text(result.get("signalType"))
                        + ";matchType=" + text(result.get("matchType"))
                        + ";pattern=" + text(result.get("pattern"))
                        + ";deviceType=" + text(result.get("deviceType"))
                        + ";confidence=" + text(result.get("confidence"))
                        + ";priority=" + text(result.get("priority"))
                        + ";enabled=" + text(result.get("enabled"))
                        + ";version=" + text(result.get("version")));
        return ResponseEntity.ok(result);
    }

    @GetMapping("/fingerprints/accuracy")
    public ResponseEntity<?> accuracy(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.DEVICE_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(dataPlaneClient.getFingerprintAccuracy(
                context, context.tenantId(), context.regionId()));
    }

    @GetMapping("/fingerprint-reviews")
    public ResponseEntity<?> listReviews(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(required = false) String status) {
        authorizationService.require(
                context, Permission.DEVICE_READ, context.tenantId(), context.regionId());
        String normalizedStatus = null;
        if (status != null && !status.isBlank()) {
            normalizedStatus = upper(status);
            if (!REVIEW_STATUSES.contains(normalizedStatus)) {
                return invalid(context, "status", "status 必须为 OPEN/CONFIRMED/CORRECTED/DISMISSED");
            }
        }
        return ResponseEntity.ok(dataPlaneClient.listFingerprintReviews(
                context, context.tenantId(), context.regionId(), normalizedStatus));
    }

    @PostMapping("/fingerprint-reviews/{reviewId}/resolve")
    public ResponseEntity<?> resolveReview(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String reviewId,
            @RequestBody(required = false) FingerprintReviewResolveRequest request) {
        authorizationService.require(
                context, Permission.DEVICE_WRITE, context.tenantId(), context.regionId());
        String normalizedReviewId = reviewId == null ? "" : reviewId.trim();
        if (!UUID_PATTERN.matcher(normalizedReviewId).matches()) {
            return invalid(context, "reviewId", "reviewId 必须为 UUID");
        }
        if (request == null) {
            return invalid(context, "request", "请求正文不能为空");
        }
        String decision = upper(request.decision());
        if (!Set.of("CONFIRMED", "CORRECTED", "DISMISSED").contains(decision)) {
            return invalid(context, "decision", "decision 必须为 CONFIRMED/CORRECTED/DISMISSED");
        }
        String reviewedType = trimToNull(request.deviceType());
        if ("CORRECTED".equals(decision) && reviewedType == null) {
            return invalid(context, "deviceType", "CORRECTED 时 deviceType 必填");
        }
        if (reviewedType != null && reviewedType.length() > 64) {
            return invalid(context, "deviceType", "deviceType 不能超过 64 字符");
        }
        String note = trimToNull(request.note());
        if (note != null && note.length() > 512) {
            return invalid(context, "note", "note 不能超过 512 字符");
        }
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("decision", decision);
        if (reviewedType != null) {
            body.put("deviceType", reviewedType);
        }
        if (note != null) {
            body.put("note", note);
        }
        Map<String, Object> result = dataPlaneClient.resolveFingerprintReview(
                context, context.tenantId(), context.regionId(), normalizedReviewId, body);
        audit(context, "fingerprint.review.resolve", "fingerprint-review:" + normalizedReviewId,
                "reviewId=" + normalizedReviewId
                        + ";decision=" + decision
                        + ";status=" + text(result.get("status"))
                        + ";observedType=" + text(result.get("observedType"))
                        + ";reviewedType=" + text(result.get("reviewedType"))
                        + ";deviceId=" + text(result.get("deviceId"))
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

    public record FingerprintRuleRequest(
            String fingerprintId,
            String name,
            String signalType,
            String matchType,
            String pattern,
            String deviceType,
            String vendor,
            String model,
            String osType,
            Double confidence,
            Integer priority,
            Boolean enabled) {}

    public record FingerprintReviewResolveRequest(
            String decision, String deviceType, String note) {}
}
