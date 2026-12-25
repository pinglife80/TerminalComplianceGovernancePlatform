package com.tcgp.controlplane.model;

import java.time.Instant;
import java.util.List;
import java.util.UUID;
import tools.jackson.databind.JsonNode;

/** 行为基线与模型治理视图（FR-AI-02/03/04、系统设计 §5.10/§6.2）。 */
public final class ModelGovernanceModels {

    private ModelGovernanceModels() {
    }

    public record ModelVersion(
            UUID id,
            UUID tenantId,
            UUID regionId,
            String name,
            int version,
            String groupKey,
            String featureVersion,
            JsonNode trainingRange,
            JsonNode metrics,
            String checksum,
            String signature,
            String owner,
            String status,
            JsonNode modelCard,
            String createdBy,
            Instant createdAt,
            Instant updatedAt) {
    }

    public record ModelRouting(
            UUID tenantId,
            UUID regionId,
            String name,
            Integer productionVersion,
            Integer previousProductionVersion,
            Integer canaryVersion,
            List<String> canaryDeviceGroups,
            Integer canaryPercent,
            String updatedBy,
            Instant updatedAt) {
    }

    public record DriftRecord(
            UUID id,
            UUID tenantId,
            UUID regionId,
            String name,
            int version,
            double psi,
            double kl,
            double thresholdPsi,
            double thresholdKl,
            String featureVersion,
            boolean breached,
            String action,
            boolean rolledBack,
            Integer activeVersion,
            String actor,
            Instant recordedAt,
            Instant createdAt) {
    }

    public record ModelSummary(
            String name,
            Integer productionVersion,
            Integer previousProductionVersion,
            Integer canaryVersion,
            List<String> canaryDeviceGroups,
            Integer canaryPercent,
            int versionCount,
            Instant updatedAt) {
    }

    public record ModelDetail(
            String name,
            ModelRouting routing,
            List<ModelVersion> versions,
            List<DriftRecord> driftRecords) {
    }

    public record ModelPage(
            List<ModelSummary> items,
            int page,
            int pageSize,
            long total) {
    }

    public record RoutingView(
            String name,
            String deviceGroup,
            Integer version,
            String status,
            Integer productionVersion,
            Integer previousProductionVersion,
            Integer canaryVersion,
            List<String> canaryDeviceGroups,
            Integer canaryPercent,
            Instant updatedAt) {
    }

    public record DriftResult(
            DriftRecord record,
            Integer activeVersion,
            boolean rolledBack,
            boolean alert) {
    }

    public record RegisterRequest(
            String name,
            Integer version,
            String groupKey,
            String featureVersion,
            JsonNode trainingRange,
            JsonNode metrics,
            String checksum,
            String signature,
            String owner,
            JsonNode modelCard) {
    }

    public record PublishRequest(
            Integer version,
            String mode,
            List<String> deviceGroups,
            Integer canaryPercent) {
    }

    public record RollbackRequest(
            Integer targetVersion,
            String reason) {
    }

    public record DriftRequest(
            Integer version,
            Double psi,
            Double kl,
            Double thresholdPsi,
            Double thresholdKl,
            String featureVersion) {
    }
}
