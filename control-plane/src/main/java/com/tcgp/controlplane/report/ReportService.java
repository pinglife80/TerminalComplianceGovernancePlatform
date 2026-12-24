package com.tcgp.controlplane.report;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.bff.BffUpstreamException;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.bff.DataPlaneClient.ComplianceReport;
import com.tcgp.controlplane.bff.DataPlaneClient.ReportMetrics;
import com.tcgp.controlplane.bff.DataPlaneClient.RuleReport;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.time.Duration;
import java.time.Instant;
import java.time.ZoneId;
import java.time.DateTimeException;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

/**
 * 控制面报表服务（M3-08、FR-RPT-01/02）：代理区域数据面只读聚合报表、按规则维度分页、
 * 捕获同租户聚合快照用于区域对比，并提供带审批/用途/水印/签名的报表导出。
 * 所有响应仅包含聚合指标，不返回设备/IP/MAC/主机名等明细。
 */
@Service
public class ReportService {

    private static final String DEFAULT_TIMEZONE = "Asia/Shanghai";
    private static final int MAX_RANGE_DAYS = 366;
    private static final int MAX_PAGE_SIZE = 200;

    private final DataPlaneClient dataPlaneClient;
    private final ReportSubscriptionStore store;
    private final AuditSink auditSink;
    private final String exportSigningKey;
    private final int maxRules;

    public ReportService(
            DataPlaneClient dataPlaneClient,
            ReportSubscriptionStore store,
            AuditSink auditSink,
            @Value("${tcgp.report.export-signing-key:}") String exportSigningKey,
            @Value("${tcgp.report.max-rules:500}") int maxRules) {
        this.dataPlaneClient = dataPlaneClient;
        this.store = store;
        this.auditSink = auditSink;
        this.exportSigningKey = exportSigningKey;
        this.maxRules = maxRules <= 0 ? 500 : maxRules;
    }

    public ComplianceReportPage complianceReport(
            TenantContext context,
            Instant from,
            Instant to,
            String timezone,
            String ruleId,
            int page,
            int pageSize) {
        int normalizedPage = Math.max(page, 1);
        int normalizedPageSize = pageSize < 1 ? 20 : Math.min(pageSize, MAX_PAGE_SIZE);
        ComplianceReport report = fetchReport(
                context,
                context.tenantId(),
                context.regionId(),
                from,
                to,
                timezone,
                ruleId);
        RegionReportSnapshot snapshot =
                captureSnapshot(context.tenantId(), context.regionId(), report, Instant.now());
        List<RuleReport> rules = report.byRule() == null ? List.of() : report.byRule();
        int total = rules.size();
        long offset = (long) (normalizedPage - 1) * normalizedPageSize;
        int fromIndex = (int) Math.min(offset, total);
        int toIndex = (int) Math.min((long) fromIndex + normalizedPageSize, total);
        ComplianceReportPage result = toPage(
                report, rules.subList(fromIndex, toIndex), normalizedPage, normalizedPageSize, total);
        audit(context, "report.compliance.query", "report:compliance",
                "from=" + snapshot.from()
                        + ";to=" + snapshot.to()
                        + ";timezone=" + result.timezone()
                        + ";ruleId=" + normalize(ruleId)
                        + ";page=" + normalizedPage
                        + ";pageSize=" + normalizedPageSize
                        + ";rules=" + total
                        + ";complianceRate=" + report.summary().complianceRate()
                        + ";coverageRate=" + report.summary().coverageRate()
                        + ";enforcementRate=" + report.summary().enforcementRate()
                        + ";falsePositiveRate=" + report.summary().falsePositiveRate());
        return result;
    }

    public RegionComparison regionComparison(
            TenantContext context, Instant from, Instant to, String timezone) {
        ComplianceReport report = fetchReport(
                context,
                context.tenantId(),
                context.regionId(),
                from,
                to,
                timezone,
                null);
        Instant capturedAt = Instant.now();
        RegionReportSnapshot current =
                captureSnapshot(context.tenantId(), context.regionId(), report, capturedAt);
        boolean tenantScope = context.roles().contains(Role.ADMIN);
        List<RegionReportSnapshot> snapshots = new ArrayList<>();
        for (RegionReportSnapshot snapshot : store.listSnapshots(context.tenantId())) {
            if (tenantScope || snapshot.regionId().equals(context.regionId())) {
                snapshots.add(snapshot);
            }
        }
        if (snapshots.stream().noneMatch(item -> item.regionId().equals(context.regionId()))) {
            snapshots.add(current);
        }
        snapshots.sort((left, right) -> left.regionId().toString().compareTo(right.regionId().toString()));
        String scope = tenantScope ? "TENANT" : "CURRENT_REGION";
        audit(context, "report.regions.view", "report:regions",
                "scope=" + scope + ";currentRegion=" + context.regionId()
                        + ";regions=" + snapshots.size());
        return new RegionComparison(
                context.tenantId(),
                context.regionId(),
                scope,
                capturedAt,
                report.metricDefinitions() == null ? Map.of() : report.metricDefinitions(),
                List.copyOf(snapshots));
    }

    public ReportExportResult export(TenantContext context, ReportExportRequest request) {
        if (request == null) {
            throw new IllegalArgumentException("导出请求体不能为空");
        }
        String approvalId = normalize(request.approvalId());
        if (approvalId.isEmpty() || approvalId.length() > 128) {
            throw new IllegalArgumentException("approvalId 长度必须在 1 到 128 之间");
        }
        String purpose = normalize(request.purpose());
        if (purpose.isEmpty() || purpose.length() > 200) {
            throw new IllegalArgumentException("purpose 长度必须在 1 到 200 之间");
        }
        if (!StringUtils.hasText(exportSigningKey)) {
            throw new BffUpstreamException(
                    HttpStatus.SERVICE_UNAVAILABLE, "DEP_503", "报表导出签名密钥未配置");
        }
        ComplianceReport report = fetchReport(
                context,
                context.tenantId(),
                context.regionId(),
                request.from(),
                request.to(),
                request.timezone(),
                request.ruleId());
        List<RuleReport> rules = report.byRule() == null ? List.of() : report.byRule();
        if (rules.size() > maxRules) {
            throw new IllegalArgumentException("规则维度记录数超过导出上限 " + maxRules + "，请缩小范围");
        }
        Instant exportedAt = Instant.now();
        String exportId = UUID.randomUUID().toString();
        String watermark = "TCGP-REPORT|"
                + context.tenantId()
                + "|"
                + context.regionId()
                + "|"
                + context.userId()
                + "|"
                + purpose
                + "|"
                + exportedAt;
        ComplianceReportPage page = toPage(
                report, rules, 1, Math.max(rules.size(), 1), rules.size());
        String signature = sign(exportSigningKey, canonical(
                exportId, context, approvalId, purpose, watermark, exportedAt, page));
        ReportExportResult result = new ReportExportResult(
                exportId,
                context.tenantId(),
                context.regionId(),
                approvalId,
                purpose,
                context.userId(),
                exportedAt,
                watermark,
                "hmac-sha256",
                signature,
                page);
        audit(context, "report.export", "report:compliance",
                "exportId=" + exportId
                        + ";approvalId=" + approvalId
                        + ";purpose=" + purpose
                        + ";watermark=" + watermark
                        + ";signature=" + signature
                        + ";ruleCount=" + rules.size());
        return result;
    }

    /**
     * 从区域数据面读取聚合报表并校验返回的租户/区域域与请求一致。
     * 供合规报表、区域对比、导出与订阅 Worker 复用；不返回任何明细字段。
     */
    public ComplianceReport fetchReport(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            Instant from,
            Instant to,
            String timezone,
            String ruleId) {
        String normalizedRuleId = normalizeRuleId(ruleId);
        String normalizedTimezone = normalizeTimezone(timezone);
        validateWindow(from, to);
        ComplianceReport report = dataPlaneClient.getComplianceReport(
                context,
                tenantId,
                regionId,
                from,
                to,
                normalizedTimezone,
                normalizedRuleId);
        if (report == null || report.summary() == null) {
            throw new BffUpstreamException(
                    HttpStatus.SERVICE_UNAVAILABLE, "DEP_503", "区域数据面返回的报表为空");
        }
        if (!tenantId.toString().equals(report.tenantId())
                || !regionId.toString().equals(report.regionId())) {
            throw new BffUpstreamException(
                    HttpStatus.SERVICE_UNAVAILABLE, "DEP_503", "区域数据面返回的报表数据域不一致");
        }
        return report;
    }

    public RegionReportSnapshot captureSnapshot(
            UUID tenantId,
            UUID regionId,
            ComplianceReport report,
            Instant capturedAt) {
        Instant generatedAt = report.generatedAt() == null ? capturedAt : report.generatedAt();
        RegionReportSnapshot snapshot = new RegionReportSnapshot(
                tenantId,
                regionId,
                StringUtils.hasText(report.timezone()) ? report.timezone() : DEFAULT_TIMEZONE,
                report.from(),
                report.to(),
                generatedAt,
                capturedAt,
                report.summary());
        store.saveSnapshot(snapshot);
        return snapshot;
    }

    private static ComplianceReportPage toPage(
            ComplianceReport report,
            List<RuleReport> rules,
            int page,
            int pageSize,
            int total) {
        return new ComplianceReportPage(
                report.tenantId(),
                report.regionId(),
                report.from(),
                report.to(),
                report.fromLocal(),
                report.toLocal(),
                report.timezone(),
                report.generatedAt(),
                report.metricDefinitions() == null ? Map.of() : report.metricDefinitions(),
                report.summary(),
                List.copyOf(rules),
                page,
                pageSize,
                total);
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

    private static String normalizeRuleId(String ruleId) {
        String value = normalize(ruleId);
        if (value.length() > 128) {
            throw new IllegalArgumentException("ruleId 长度不能超过 128");
        }
        return value;
    }

    private static String normalizeTimezone(String timezone) {
        String value = normalize(timezone);
        if (value.isEmpty()) {
            return null;
        }
        if (value.length() > 64) {
            throw new IllegalArgumentException("timezone 长度不能超过 64");
        }
        try {
            ZoneId.of(value);
        } catch (DateTimeException ex) {
            throw new IllegalArgumentException("timezone 必须为合法 IANA 时区");
        }
        return value;
    }

    private static void validateWindow(Instant from, Instant to) {
        if (from != null && to != null) {
            if (from.isAfter(to)) {
                throw new IllegalArgumentException("from 必须早于或等于 to");
            }
            if (Duration.between(from, to).compareTo(Duration.ofDays(MAX_RANGE_DAYS)) > 0) {
                throw new IllegalArgumentException("报表时间范围不能超过 366 天");
            }
        }
    }

    private static String canonical(
            String exportId,
            TenantContext context,
            String approvalId,
            String purpose,
            String watermark,
            Instant exportedAt,
            ComplianceReportPage page) {
        StringBuilder builder = new StringBuilder();
        builder.append("exportId=").append(exportId)
                .append("|tenant=").append(context.tenantId())
                .append("|region=").append(context.regionId())
                .append("|approvalId=").append(approvalId)
                .append("|purpose=").append(purpose)
                .append("|watermark=").append(watermark)
                .append("|exportedAt=").append(exportedAt)
                .append("|timezone=").append(page.timezone())
                .append("|from=").append(page.from())
                .append("|to=").append(page.to())
                .append("|summary=");
        appendMetrics(builder, page.summary());
        builder.append("|rules=");
        for (RuleReport rule : page.byRule()) {
            builder.append(rule.ruleId()).append(':')
                    .append(rule.ruleVersion()).append(':')
                    .append(rule.total()).append(':')
                    .append(rule.pass()).append(':')
                    .append(rule.fail()).append(':')
                    .append(rule.actionTotal()).append(':')
                    .append(rule.effective()).append(':')
                    .append(rule.rolledBack()).append(';');
        }
        return builder.toString();
    }

    private static void appendMetrics(StringBuilder builder, ReportMetrics metrics) {
        builder.append(metrics.totalDevices()).append(':')
                .append(metrics.evaluatedDevices()).append(':')
                .append(metrics.complianceTotal()).append(':')
                .append(metrics.pass()).append(':')
                .append(metrics.fail()).append(':')
                .append(metrics.unknown()).append(':')
                .append(metrics.actionTotal()).append(':')
                .append(metrics.effective()).append(':')
                .append(metrics.failed()).append(':')
                .append(metrics.rolledBack()).append(':')
                .append(metrics.alertTotal());
    }

    private static String sign(String key, String payload) {
        try {
            Mac mac = Mac.getInstance("HmacSHA256");
            mac.init(new SecretKeySpec(key.getBytes(StandardCharsets.UTF_8), "HmacSHA256"));
            return HexFormat.of().formatHex(mac.doFinal(payload.getBytes(StandardCharsets.UTF_8)));
        } catch (GeneralSecurityException ex) {
            throw new IllegalStateException("报表导出签名失败", ex);
        }
    }

    static String normalize(String value) {
        return value == null ? "" : value.trim();
    }
}
