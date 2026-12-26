package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AccessDeniedException;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.time.format.DateTimeParseException;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 区域联邦查询 BFF 接口：将聚合查询下推到目标区域数据面执行，仅返回聚合结果，
 * 明细不出域；跨区域/跨租户请求由服务端授权拒绝并写入控制面审计（FR-GOV-07、D7）。
 */
@RestController
@RequestMapping("/api/v1/regions")
@Validated
public class FederationController {

    private static final Set<String> VERDICTS = Set.of("PASS", "FAIL", "UNKNOWN");
    private static final Set<String> RISK_LEVELS = Set.of("LOW", "MEDIUM", "HIGH", "CRITICAL");
    private static final Set<String> DEVICE_FIELDS = Set.of(
            "deviceIdHash",
            "hostnameMasked",
            "ipMasked",
            "macMasked",
            "accountMasked",
            "deviceGroup",
            "status",
            "riskLevel",
            "lastSeenAt",
            "latestResultId",
            "latestVerdict",
            "latestEvaluatedAt");
    private static final int MAX_RULE_ID_LENGTH = 128;
    private static final int MAX_CURSOR_LENGTH = 512;

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public FederationController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
    }

    @PostMapping("/{regionId}/query")
    public ResponseEntity<?> query(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable UUID regionId,
            @RequestParam(required = false) UUID tenantId,
            @RequestBody(required = false) FederationQueryRequest request) {
        UUID targetTenantId = tenantId != null ? tenantId : context.tenantId();
        authorizationService.require(
                context, Permission.DEVICE_READ, targetTenantId, regionId);
        if (request == null) {
            return invalid(context, "request", "请求正文不能为空");
        }

        String verdict = normalizeFilter(request.verdict(), VERDICTS);
        if (verdict == null) {
            return invalid(context, "verdict", "verdict 取值非法");
        }
        String riskLevel = normalizeFilter(request.riskLevel(), RISK_LEVELS);
        if (riskLevel == null) {
            return invalid(context, "riskLevel", "riskLevel 取值非法");
        }
        String ruleId = request.ruleId() == null ? "" : request.ruleId().trim();
        if (ruleId.length() > MAX_RULE_ID_LENGTH) {
            return invalid(context, "ruleId", "ruleId 长度不能超过 128");
        }
        Instant startTime;
        Instant endTime;
        try {
            startTime = parseInstant(request.startTime());
        } catch (DateTimeParseException ex) {
            return invalid(context, "startTime", "startTime 必须为 RFC3339 时间");
        }
        try {
            endTime = parseInstant(request.endTime());
        } catch (DateTimeParseException ex) {
            return invalid(context, "endTime", "endTime 必须为 RFC3339 时间");
        }
        if (startTime != null && endTime != null && startTime.isAfter(endTime)) {
            return invalid(context, "startTime", "startTime 必须早于或等于 endTime");
        }

        DataPlaneClient.FederationAggregate aggregate = dataPlaneClient.queryFederation(
                context,
                targetTenantId,
                regionId,
                verdict,
                riskLevel,
                ruleId,
                startTime,
                endTime);

        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                "federation.query",
                "region:" + regionId,
                null,
                "total=" + aggregate.total()
                        + ";pass=" + aggregate.pass()
                        + ";fail=" + aggregate.fail()
                        + ";unknown=" + aggregate.unknown(),
                "ALLOW",
                filterSummary(verdict, riskLevel, ruleId, startTime, endTime),
                context.requestId(),
                context.userAgent(),
                Instant.now()));
        return ResponseEntity.ok(aggregate);
    }

    @PostMapping("/{regionId}/devices")
    public ResponseEntity<?> devices(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable UUID regionId,
            @RequestParam(required = false) UUID tenantId,
            @RequestBody(required = false) FederationDeviceQueryRequest request) {
        UUID targetTenantId = tenantId != null ? tenantId : context.tenantId();
        String deviceGroup = authorizationService.normalizeDeviceGroupFilter(
                request == null ? null : request.deviceGroup());
        authorizationService.require(
                context, Permission.DEVICE_READ, targetTenantId, regionId, deviceGroup);
        if (request == null) {
            return invalid(context, "request", "请求正文不能为空");
        }
        String verdict = normalizeFilter(request.verdict(), VERDICTS);
        if (verdict == null) {
            return invalid(context, "verdict", "verdict 取值非法");
        }
        String riskLevel = normalizeFilter(request.riskLevel(), RISK_LEVELS);
        if (riskLevel == null) {
            return invalid(context, "riskLevel", "riskLevel 取值非法");
        }
        String ruleId = request.ruleId() == null ? "" : request.ruleId().trim();
        if (ruleId.length() > MAX_RULE_ID_LENGTH) {
            return invalid(context, "ruleId", "ruleId 长度不能超过 128");
        }
        Instant startTime;
        Instant endTime;
        try {
            startTime = parseInstant(request.startTime());
        } catch (DateTimeParseException ex) {
            return invalid(context, "startTime", "startTime 必须为 RFC3339 时间");
        }
        try {
            endTime = parseInstant(request.endTime());
        } catch (DateTimeParseException ex) {
            return invalid(context, "endTime", "endTime 必须为 RFC3339 时间");
        }
        if (startTime != null && endTime != null && startTime.isAfter(endTime)) {
            return invalid(context, "startTime", "startTime 必须早于或等于 endTime");
        }
        String cursor = request.cursor() == null ? "" : request.cursor().trim();
        if (cursor.length() > MAX_CURSOR_LENGTH) {
            return invalid(context, "cursor", "cursor 长度不能超过 512");
        }
        Integer pageSize = request.pageSize();
        if (pageSize != null && (pageSize < 1 || pageSize > 200)) {
            return invalid(context, "pageSize", "pageSize 必须在 1 到 200 之间");
        }
        List<String> fields = request.fields() == null ? List.of() : request.fields();
        for (String field : fields) {
            if (field == null || !DEVICE_FIELDS.contains(field.trim())) {
                throw new AccessDeniedException(
                        Permission.DEVICE_READ,
                        targetTenantId,
                        regionId,
                        String.valueOf(field),
                        AccessDeniedException.FIELD_DENIED);
            }
        }
        List<String> normalizedFields = fields.stream()
                .map(String::trim)
                .distinct()
                .toList();

        Map<String, Object> body = new LinkedHashMap<>();
        if (!verdict.isEmpty()) {
            body.put("verdict", verdict);
        }
        if (!riskLevel.isEmpty()) {
            body.put("riskLevel", riskLevel);
        }
        if (!ruleId.isEmpty()) {
            body.put("ruleId", ruleId);
        }
        if (deviceGroup != null) {
            body.put("deviceGroup", deviceGroup);
        }
        if (startTime != null) {
            body.put("startTime", startTime.toString());
        }
        if (endTime != null) {
            body.put("endTime", endTime.toString());
        }
        if (!cursor.isEmpty()) {
            body.put("cursor", cursor);
        }
        if (pageSize != null) {
            body.put("pageSize", pageSize);
        }
        if (!normalizedFields.isEmpty()) {
            body.put("fields", normalizedFields);
        }
        DataPlaneClient.FederationDevicePage page = dataPlaneClient.queryFederationDevices(
                context, targetTenantId, regionId, body);

        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                "federation.devices",
                "region:" + regionId,
                null,
                "total=" + page.total() + ";items=" + (page.items() == null ? 0 : page.items().size())
                        + ";nextCursor=" + (page.nextCursor() == null ? "" : page.nextCursor()),
                "ALLOW",
                filterSummary(verdict, riskLevel, ruleId, startTime, endTime)
                        + ",deviceGroup=" + (deviceGroup == null ? "" : deviceGroup)
                        + ",fields=" + String.join("|", normalizedFields),
                context.requestId(),
                context.userAgent(),
                Instant.now()));
        return ResponseEntity.ok(page);
    }

    private static String normalizeFilter(String raw, Set<String> allowed) {
        if (raw == null || raw.isBlank()) {
            return "";
        }
        String normalized = raw.trim().toUpperCase(Locale.ROOT);
        return allowed.contains(normalized) ? normalized : null;
    }

    private static Instant parseInstant(String raw) {
        if (raw == null || raw.isBlank()) {
            return null;
        }
        return Instant.parse(raw.trim());
    }

    private static String filterSummary(
            String verdict, String riskLevel, String ruleId, Instant startTime, Instant endTime) {
        return "verdict=" + verdict
                + ",riskLevel=" + riskLevel
                + ",ruleId=" + ruleId
                + ",startTime=" + (startTime == null ? "" : startTime)
                + ",endTime=" + (endTime == null ? "" : endTime);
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

    public record FederationQueryRequest(
            String verdict,
            String riskLevel,
            String ruleId,
            String startTime,
            String endTime) {}

    public record FederationDeviceQueryRequest(
            String verdict,
            String riskLevel,
            String ruleId,
            String deviceGroup,
            String startTime,
            String endTime,
            String cursor,
            Integer pageSize,
            List<String> fields) {}
}
