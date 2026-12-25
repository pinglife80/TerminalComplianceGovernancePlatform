package com.tcgp.controlplane.slo;

import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.UUID;

/** M4-04 SLO、错误预算与发布冻结模型（FR-OBS-02、系统设计 §11.3/§12.4）。 */
public final class SloModels {

    private SloModels() {
    }

    public record SloDefinition(
            String id,
            String name,
            String description,
            double target,
            String window,
            String unit) {
    }

    public record SloView(
            String id,
            String name,
            String description,
            double target,
            String window,
            boolean available,
            Double sli,
            Double errorBudgetRemaining,
            Map<String, Double> ratios,
            Map<String, Double> burnRates,
            String status,
            String reason,
            boolean alerting) {
    }

    public record ReleaseFreezeStatus(
            UUID tenantId,
            UUID regionId,
            boolean frozen,
            String source,
            String triggerSlo,
            String reason,
            Double errorBudgetRemaining,
            String changeTicket,
            String updatedBy,
            Instant updatedAt,
            int version) {
    }

    public record SloDashboard(
            UUID tenantId,
            UUID regionId,
            Instant evaluatedAt,
            boolean prometheusAvailable,
            String overallStatus,
            List<SloView> slos,
            ReleaseFreezeStatus freeze) {
    }

    public record SloEvaluationResult(
            UUID tenantId,
            UUID regionId,
            Instant evaluatedAt,
            boolean prometheusAvailable,
            String overallStatus,
            ReleaseFreezeStatus freeze,
            List<SloView> slos,
            int alertsPublished,
            int alertsResolved) {
    }

    public record SloFreezeRequest(Boolean frozen, String reason, String changeTicket) {
    }

    public record SloFreezeState(
            UUID tenantId,
            UUID regionId,
            boolean frozen,
            String source,
            String triggerSlo,
            String reason,
            Double errorBudgetRemaining,
            String changeTicket,
            String updatedBy,
            Instant updatedAt,
            int version) {

        public ReleaseFreezeStatus toStatus() {
            return new ReleaseFreezeStatus(
                    tenantId,
                    regionId,
                    frozen,
                    source,
                    triggerSlo,
                    reason,
                    errorBudgetRemaining,
                    changeTicket,
                    updatedBy,
                    updatedAt,
                    version);
        }
    }

    public record SloAlert(
            String kind,
            String level,
            String title,
            String message,
            String ruleId,
            String dedupeKey,
            String actor,
            Instant occurredAt) {
    }
}
