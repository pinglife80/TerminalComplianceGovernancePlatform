package com.tcgp.controlplane.model;

import com.tcgp.controlplane.model.ModelGovernanceModels.DriftRecord;
import com.tcgp.controlplane.model.ModelGovernanceModels.ModelRouting;
import com.tcgp.controlplane.model.ModelGovernanceModels.ModelVersion;
import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;

/** 模型治理仓储：模型版本、路由与漂移记录按租户与区域隔离（RLS）。 */
public interface ModelStore {

    void scope(UUID tenantId, UUID regionId);

    void lockModel(UUID tenantId, UUID regionId, String name);

    List<ModelVersion> listVersions(UUID tenantId, UUID regionId, String name);

    Optional<ModelVersion> findVersion(UUID tenantId, UUID regionId, String name, int version);

    void insertVersion(ModelVersion version);

    void updateVersionStatus(
            UUID tenantId, UUID regionId, String name, int version, String status, Instant updatedAt);

    List<ModelRouting> listRoutings(UUID tenantId, UUID regionId);

    Optional<ModelRouting> findRouting(UUID tenantId, UUID regionId, String name);

    void saveRouting(ModelRouting routing);

    void insertDrift(DriftRecord record);

    List<DriftRecord> listDrift(UUID tenantId, UUID regionId, String name);
}
