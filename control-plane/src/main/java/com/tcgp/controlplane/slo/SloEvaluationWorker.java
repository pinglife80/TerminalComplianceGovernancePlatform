package com.tcgp.controlplane.slo;

import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;
import org.springframework.util.StringUtils;

/**
 * SLO 周期评估调度器（FR-OBS-02）：按 {@code SLO_EVALUATION_SCOPES}（tenantId=regionId;...）
 * 周期评估并自动冻结/解除、发布/恢复 SLO 告警；未配置作用域时不执行（本地/测试默认无副作用）。
 */
@Component
@ConditionalOnProperty(
        name = "tcgp.slo.worker-enabled",
        havingValue = "true",
        matchIfMissing = true)
public class SloEvaluationWorker {

    private static final Logger LOGGER = LoggerFactory.getLogger(SloEvaluationWorker.class);

    private final SloService sloService;
    private final List<Scope> scopes;

    public SloEvaluationWorker(
            SloService sloService,
            @Value("${tcgp.slo.scopes:}") String rawScopes) {
        this.sloService = sloService;
        this.scopes = parseScopes(rawScopes);
    }

    @Scheduled(
            initialDelayString = "${tcgp.slo.initial-delay-ms:30000}",
            fixedDelayString = "${tcgp.slo.evaluation-interval-ms:60000}")
    public void evaluateScopes() {
        for (Scope scope : scopes) {
            try {
                TenantContext context = new TenantContext(
                        scope.tenantId(),
                        scope.regionId(),
                        "system:slo-evaluator",
                        Set.of(Role.ADMIN),
                        "slo-worker",
                        "slo-worker");
                var result = sloService.evaluate(context);
                if (result.freeze().frozen() || result.alertsPublished() > 0) {
                    LOGGER.info(
                            "SLO evaluation tenant={} region={} frozen={} source={} published={}",
                            scope.tenantId(),
                            scope.regionId(),
                            result.freeze().frozen(),
                            result.freeze().source(),
                            result.alertsPublished());
                }
            } catch (RuntimeException ex) {
                LOGGER.warn(
                        "SLO evaluation failed tenant={} region={}: {}",
                        scope.tenantId(),
                        scope.regionId(),
                        ex.getMessage());
            }
        }
    }

    static List<Scope> parseScopes(String raw) {
        List<Scope> parsed = new ArrayList<>();
        if (!StringUtils.hasText(raw)) {
            return parsed;
        }
        for (String entry : raw.split(";")) {
            String trimmed = entry.trim();
            if (trimmed.isEmpty()) {
                continue;
            }
            int separator = trimmed.indexOf('=');
            if (separator <= 0 || separator == trimmed.length() - 1) {
                throw new IllegalStateException("SLO_EVALUATION_SCOPES 条目格式应为 tenantId=regionId");
            }
            try {
                UUID tenantId = UUID.fromString(trimmed.substring(0, separator).trim());
                UUID regionId = UUID.fromString(trimmed.substring(separator + 1).trim());
                parsed.add(new Scope(tenantId, regionId));
            } catch (IllegalArgumentException ex) {
                throw new IllegalStateException(
                        "SLO_EVALUATION_SCOPES 的 tenantId/regionId 必须为 UUID", ex);
            }
        }
        return parsed;
    }

    record Scope(UUID tenantId, UUID regionId) {
    }
}
