package com.tcgp.controlplane.api;

import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.rule.RuleReleaseService;
import com.tcgp.controlplane.rule.RuleReleaseService.ReleaseDiff;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.Supplier;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RestController;

/**
 * M1 运行验证聚合接口：控制面规则对账指标 + 区域数据面健康、采集、检测、处置与指标。
 * 供门户“运行验证”页面在一个请求内验收 M1 已实现的观测与演示能力。
 */
@RestController
public class RuntimeBffController {

    private final AuthorizationService authorizationService;
    private final RuleReleaseService releaseService;
    private final DataPlaneClient dataPlaneClient;
    private final ObjectProvider<DemoJourneyController> demoJourneyController;

    public RuntimeBffController(
            AuthorizationService authorizationService,
            RuleReleaseService releaseService,
            DataPlaneClient dataPlaneClient,
            ObjectProvider<DemoJourneyController> demoJourneyController) {
        this.authorizationService = authorizationService;
        this.releaseService = releaseService;
        this.dataPlaneClient = dataPlaneClient;
        this.demoJourneyController = demoJourneyController;
    }

    @GetMapping("/api/v1/bff/runtime")
    public RuntimeOverview runtime(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.ENFORCEMENT_READ, context.tenantId(), context.regionId());

        List<ReleaseDiff> diffs = releaseService.diff(context);
        long outOfSync = diffs.stream().filter(item -> !item.inSync()).count();
        Map<String, Object> metrics = new LinkedHashMap<>();
        metrics.put("rulesTotal", diffs.size());
        metrics.put("reconciliationDiff", outOfSync);
        Map<String, Object> controlPlane = new LinkedHashMap<>();
        controlPlane.put("status", "UP");
        controlPlane.put("metrics", metrics);

        Map<String, Object> dataPlane = new LinkedHashMap<>();
        boolean[] partial = {false};
        dataPlane.put("health", section(partial, () ->
                dataPlaneClient.getHealth(context, context.tenantId(), context.regionId())));
        dataPlane.put("ingest", section(partial, () ->
                dataPlaneClient.getIngestStats(context, context.tenantId(), context.regionId())));
        dataPlane.put("detection", section(partial, () ->
                dataPlaneClient.getDetectionStats(context, context.tenantId(), context.regionId())));
        dataPlane.put("enforcement", section(partial, () ->
                dataPlaneClient.getEnforcementStats(context, context.tenantId(), context.regionId())));
        dataPlane.put("metrics", section(partial, () ->
                dataPlaneClient.getMetrics(context, context.tenantId(), context.regionId())));
        boolean reachable = !(dataPlane.get("health") instanceof Map<?, ?> health
                && health.containsKey("error"));
        return new RuntimeOverview(
                context.tenantId(),
                context.regionId(),
                partial[0],
                reachable,
                controlPlane,
                dataPlane,
                demoJourneyController.getIfAvailable() != null,
                Instant.now());
    }

    private static Object section(boolean[] partial, Supplier<Map<String, Object>> call) {
        try {
            return call.get();
        } catch (RuntimeException ex) {
            partial[0] = true;
            Map<String, Object> error = new LinkedHashMap<>();
            error.put("error", ex.getMessage());
            return error;
        }
    }

    public record RuntimeOverview(
            java.util.UUID tenantId,
            java.util.UUID regionId,
            boolean partial,
            boolean dataPlaneReachable,
            Map<String, Object> controlPlane,
            Map<String, Object> dataPlane,
            boolean demoEnabled,
            Instant collectedAt) {}
}
