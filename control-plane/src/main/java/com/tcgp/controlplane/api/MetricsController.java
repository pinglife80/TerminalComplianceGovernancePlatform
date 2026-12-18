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

    public record MetricsResponse(
            UUID tenantId, UUID regionId, int rulesTotal, long reconciliationDiff) {
    }
}
