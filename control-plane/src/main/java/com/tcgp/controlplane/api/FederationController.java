package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.time.format.DateTimeParseException;
import java.util.List;
import java.util.Locale;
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
    private static final int MAX_RULE_ID_LENGTH = 128;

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
}
