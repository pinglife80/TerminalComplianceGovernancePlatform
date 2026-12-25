package com.tcgp.controlplane.model;

import com.tcgp.controlplane.model.ModelGovernanceExceptions.Conflict;
import com.tcgp.controlplane.model.ModelGovernanceModels.DriftRecord;
import com.tcgp.controlplane.model.ModelGovernanceModels.ModelRouting;
import com.tcgp.controlplane.model.ModelGovernanceModels.ModelVersion;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** 模型治理内存仓储：仅用于本地 demo/测试；生产使用 PostgreSQL 仓储。 */
@Component
@ConditionalOnProperty(name = "tcgp.model.store", havingValue = "memory")
public class InMemoryModelStore implements ModelStore {

    private final Map<String, ModelVersion> versions = new LinkedHashMap<>();
    private final Map<String, ModelRouting> routings = new LinkedHashMap<>();
    private final List<DriftRecord> driftRecords = new ArrayList<>();

    @Override
    public synchronized void scope(UUID tenantId, UUID regionId) {
    }

    @Override
    public synchronized void lockModel(UUID tenantId, UUID regionId, String name) {
    }

    @Override
    public synchronized List<ModelVersion> listVersions(UUID tenantId, UUID regionId, String name) {
        return versions.values().stream()
                .filter(item -> item.tenantId().equals(tenantId) && item.regionId().equals(regionId))
                .filter(item -> name == null || item.name().equals(name))
                .sorted(Comparator.comparing(ModelVersion::name).thenComparingInt(ModelVersion::version))
                .toList();
    }

    @Override
    public synchronized Optional<ModelVersion> findVersion(
            UUID tenantId, UUID regionId, String name, int version) {
        return Optional.ofNullable(versions.get(versionKey(tenantId, regionId, name, version)));
    }

    @Override
    public synchronized void insertVersion(ModelVersion version) {
        String key = versionKey(version.tenantId(), version.regionId(), version.name(), version.version());
        if (versions.containsKey(key)) {
            throw new Conflict("模型版本已存在且不可覆盖: " + version.name() + "@v" + version.version());
        }
        versions.put(key, version);
    }

    @Override
    public synchronized void updateVersionStatus(
            UUID tenantId, UUID regionId, String name, int version, String status, Instant updatedAt) {
        String key = versionKey(tenantId, regionId, name, version);
        ModelVersion existing = versions.get(key);
        if (existing == null) {
            throw new Conflict("模型版本不存在: " + name + "@v" + version);
        }
        versions.put(key, new ModelVersion(
                existing.id(),
                existing.tenantId(),
                existing.regionId(),
                existing.name(),
                existing.version(),
                existing.groupKey(),
                existing.featureVersion(),
                existing.trainingRange(),
                existing.metrics(),
                existing.checksum(),
                existing.signature(),
                existing.owner(),
                status,
                existing.modelCard(),
                existing.createdBy(),
                existing.createdAt(),
                updatedAt));
    }

    @Override
    public synchronized List<ModelRouting> listRoutings(UUID tenantId, UUID regionId) {
        return routings.values().stream()
                .filter(item -> item.tenantId().equals(tenantId) && item.regionId().equals(regionId))
                .sorted(Comparator.comparing(ModelRouting::name))
                .toList();
    }

    @Override
    public synchronized Optional<ModelRouting> findRouting(UUID tenantId, UUID regionId, String name) {
        return Optional.ofNullable(routings.get(routingKey(tenantId, regionId, name)));
    }

    @Override
    public synchronized void saveRouting(ModelRouting routing) {
        routings.put(routingKey(routing.tenantId(), routing.regionId(), routing.name()), routing);
    }

    @Override
    public synchronized void insertDrift(DriftRecord record) {
        driftRecords.add(record);
    }

    @Override
    public synchronized List<DriftRecord> listDrift(UUID tenantId, UUID regionId, String name) {
        return driftRecords.stream()
                .filter(item -> item.tenantId().equals(tenantId) && item.regionId().equals(regionId))
                .filter(item -> name == null || item.name().equals(name))
                .sorted(Comparator.comparing(DriftRecord::recordedAt).reversed())
                .toList();
    }

    private static String versionKey(UUID tenantId, UUID regionId, String name, int version) {
        return tenantId + "|" + regionId + "|" + name + "|" + version;
    }

    private static String routingKey(UUID tenantId, UUID regionId, String name) {
        return tenantId + "|" + regionId + "|" + name;
    }
}
