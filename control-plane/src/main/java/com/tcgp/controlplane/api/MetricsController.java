package com.tcgp.controlplane.api;

import com.tcgp.controlplane.rule.RuleReleaseService;
import com.tcgp.controlplane.rule.RuleReleaseService.ReleaseDiff;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.util.List;
import java.util.UUID;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RestController;

/**
 * 控制面核心指标：当前租户/区域的规则对账差异。对应系统设计 §11.1。
 */
@RestController
public class MetricsController {

    private final AuthorizationService authorizationService;
    private final RuleReleaseService releaseService;

    public MetricsController(
            AuthorizationService authorizationService, RuleReleaseService releaseService) {
        this.authorizationService = authorizationService;
        this.releaseService = releaseService;
    }

    @GetMapping("/api/v1/metrics")
    public MetricsResponse metrics(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.RULE_READ, context.tenantId(), context.regionId());
        List<ReleaseDiff> diffs = releaseService.diff(context);
        long outOfSync = diffs.stream().filter(item -> !item.inSync()).count();
        return new MetricsResponse(context.tenantId(), context.regionId(), diffs.size(), outOfSync);
    }

    /**
     * Prometheus 文本导出。抓取请求必须携带租户/区域上下文，
     * 每个租户/区域使用独立抓取任务，避免跨域聚合。
     */
    @GetMapping(
            value = "/api/v1/metrics:prometheus",
            produces = "text/plain; version=0.0.4; charset=utf-8")
    public String prometheus(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        MetricsResponse metrics = metrics(context);
        String labels = "tenant_id=\"" + metrics.tenantId() + "\",region_id=\""
                + metrics.regionId() + "\"";
        return "# HELP tcgp_rules_total 当前租户/区域的期望规则数。\n"
                + "# TYPE tcgp_rules_total gauge\n"
                + "tcgp_rules_total{" + labels + "} " + metrics.rulesTotal() + "\n"
                + "# HELP tcgp_reconciliation_diff 当前租户/区域与区域实际状态的规则差异数。\n"
                + "# TYPE tcgp_reconciliation_diff gauge\n"
                + "tcgp_reconciliation_diff{" + labels + "} "
                + metrics.reconciliationDiff() + "\n";
    }

    public record MetricsResponse(
            UUID tenantId, UUID regionId, int rulesTotal, long reconciliationDiff) {
    }
}
