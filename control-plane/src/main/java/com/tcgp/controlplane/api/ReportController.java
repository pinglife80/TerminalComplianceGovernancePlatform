package com.tcgp.controlplane.api;

import com.tcgp.controlplane.report.ComplianceReportPage;
import com.tcgp.controlplane.report.RegionComparison;
import com.tcgp.controlplane.report.ReportExportRequest;
import com.tcgp.controlplane.report.ReportExportResult;
import com.tcgp.controlplane.report.ReportService;
import com.tcgp.controlplane.report.ReportSubscription;
import com.tcgp.controlplane.report.ReportSubscriptionPage;
import com.tcgp.controlplane.report.ReportSubscriptionRequest;
import com.tcgp.controlplane.report.ReportSubscriptionRun;
import com.tcgp.controlplane.report.ReportSubscriptionRunPage;
import com.tcgp.controlplane.report.ReportSubscriptionService;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import java.time.Instant;
import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 报表与订阅接口（M3-08、FR-RPT-01/02）：合规率/覆盖率/处置率/误报率与规则维度聚合、
 * 同租户区域对比聚合快照、带审批/水印/签名的报表导出，以及定时订阅与失败重试运行记录。
 * 所有接口强制 RBAC 与租户/区域范围校验，仅返回聚合指标，不返回跨区域明细。
 */
@RestController
@Validated
public class ReportController {

    private final AuthorizationService authorizationService;
    private final ReportService reportService;
    private final ReportSubscriptionService subscriptionService;

    public ReportController(
            AuthorizationService authorizationService,
            ReportService reportService,
            ReportSubscriptionService subscriptionService) {
        this.authorizationService = authorizationService;
        this.reportService = reportService;
        this.subscriptionService = subscriptionService;
    }

    @GetMapping("/api/v1/reports/compliance")
    public ResponseEntity<ComplianceReportPage> compliance(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(required = false)
                    @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME) Instant from,
            @RequestParam(required = false)
                    @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME) Instant to,
            @RequestParam(required = false) String timezone,
            @RequestParam(required = false) String ruleId,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize) {
        authorizationService.require(
                context, Permission.REPORT_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(reportService.complianceReport(
                context, from, to, timezone, ruleId, page, pageSize));
    }

    @GetMapping("/api/v1/reports/regions")
    public ResponseEntity<RegionComparison> regions(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(required = false)
                    @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME) Instant from,
            @RequestParam(required = false)
                    @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME) Instant to,
            @RequestParam(required = false) String timezone) {
        authorizationService.require(
                context, Permission.REPORT_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(reportService.regionComparison(context, from, to, timezone));
    }

    @PostMapping("/api/v1/reports/export")
    public ResponseEntity<ReportExportResult> export(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) ReportExportRequest request) {
        authorizationService.require(
                context, Permission.REPORT_EXPORT, context.tenantId(), context.regionId());
        return ResponseEntity.ok(reportService.export(context, request));
    }

    @GetMapping("/api/v1/reports/subscriptions")
    public ResponseEntity<ReportSubscriptionPage> listSubscriptions(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize) {
        authorizationService.require(
                context, Permission.REPORT_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(subscriptionService.list(context, page, pageSize));
    }

    @PostMapping("/api/v1/reports/subscriptions")
    public ResponseEntity<ReportSubscription> createSubscription(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) ReportSubscriptionRequest request) {
        authorizationService.require(
                context, Permission.REPORT_WRITE, context.tenantId(), context.regionId());
        return ResponseEntity.status(HttpStatus.CREATED)
                .body(subscriptionService.create(context, request));
    }

    @PutMapping("/api/v1/reports/subscriptions/{subscriptionId}")
    public ResponseEntity<ReportSubscription> updateSubscription(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String subscriptionId,
            @RequestBody(required = false) ReportSubscriptionRequest request) {
        authorizationService.require(
                context, Permission.REPORT_WRITE, context.tenantId(), context.regionId());
        return ResponseEntity.ok(subscriptionService.update(context, subscriptionId, request));
    }

    @PostMapping("/api/v1/reports/subscriptions/{subscriptionId}:run")
    public ResponseEntity<ReportSubscriptionRun> runSubscription(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String subscriptionId) {
        authorizationService.require(
                context, Permission.REPORT_WRITE, context.tenantId(), context.regionId());
        return ResponseEntity.ok(subscriptionService.runNow(context, subscriptionId));
    }

    @GetMapping("/api/v1/reports/subscriptions/{subscriptionId}/runs")
    public ResponseEntity<ReportSubscriptionRunPage> listSubscriptionRuns(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String subscriptionId,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize) {
        authorizationService.require(
                context, Permission.REPORT_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(
                subscriptionService.listRuns(context, subscriptionId, page, pageSize));
    }
}
