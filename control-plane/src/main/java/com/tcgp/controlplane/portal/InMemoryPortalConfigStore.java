package com.tcgp.controlplane.portal;

import com.tcgp.controlplane.portal.PortalModels.PortalConfig;
import com.tcgp.controlplane.portal.PortalModels.PortalConfigVersion;
import java.time.Instant;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.TreeMap;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** 门户配置内存仓储：仅用于本地 demo/测试；生产使用 PostgreSQL 仓储。 */
@Component
@ConditionalOnProperty(name = "tcgp.portal.store", havingValue = "memory")
public class InMemoryPortalConfigStore implements PortalConfigStore {

    private final Map<String, PortalConfig> configs = new LinkedHashMap<>();
    private final Map<String, TreeMap<Integer, PortalConfigVersion>> versions = new LinkedHashMap<>();

    @Override
    public void scope(UUID tenantId, UUID regionId) {
        // 内存仓储按 key 隔离。
    }

    @Override
    public synchronized Optional<PortalConfig> find(UUID tenantId, UUID regionId) {
        return Optional.ofNullable(configs.get(key(tenantId, regionId)));
    }

    @Override
    public synchronized PortalConfig save(PortalConfig config) {
        configs.put(key(config.tenantId(), config.regionId()), config);
        return config;
    }

    @Override
    public synchronized List<PortalConfigVersion> listVersions(UUID tenantId, UUID regionId) {
        TreeMap<Integer, PortalConfigVersion> entries = versions.get(key(tenantId, regionId));
        if (entries == null) {
            return List.of();
        }
        return List.copyOf(new ArrayList<>(entries.descendingMap().values()));
    }

    @Override
    public synchronized Optional<PortalConfigVersion> findVersion(
            UUID tenantId, UUID regionId, int version) {
        TreeMap<Integer, PortalConfigVersion> entries = versions.get(key(tenantId, regionId));
        return entries == null
                ? Optional.empty()
                : Optional.ofNullable(entries.get(version));
    }

    @Override
    public synchronized PortalConfigVersion saveVersion(PortalConfigVersion version) {
        versions.computeIfAbsent(key(version.tenantId(), version.regionId()), ignored -> new TreeMap<>())
                .put(version.version(), version);
        return version;
    }

    @Override
    public synchronized void updateVersionStatus(
            UUID tenantId,
            UUID regionId,
            int version,
            String status,
            String publishedBy,
            Instant publishedAt) {
        TreeMap<Integer, PortalConfigVersion> entries = versions.get(key(tenantId, regionId));
        if (entries == null) {
            return;
        }
        PortalConfigVersion existing = entries.get(version);
        if (existing == null) {
            return;
        }
        entries.put(
                version,
                new PortalConfigVersion(
                        existing.tenantId(),
                        existing.regionId(),
                        existing.version(),
                        status,
                        existing.config(),
                        existing.sourceVersion(),
                        existing.createdBy(),
                        existing.createdAt(),
                        publishedBy,
                        publishedAt));
    }

    @Override
    public synchronized void supersedePublishedVersions(
            UUID tenantId, UUID regionId, int exceptVersion) {
        TreeMap<Integer, PortalConfigVersion> entries = versions.get(key(tenantId, regionId));
        if (entries == null) {
            return;
        }
        for (Map.Entry<Integer, PortalConfigVersion> entry : entries.entrySet()) {
            PortalConfigVersion current = entry.getValue();
            if (entry.getKey() != exceptVersion && "PUBLISHED".equals(current.status())) {
                entry.setValue(new PortalConfigVersion(
                        current.tenantId(),
                        current.regionId(),
                        current.version(),
                        "SUPERSEDED",
                        current.config(),
                        current.sourceVersion(),
                        current.createdBy(),
                        current.createdAt(),
                        current.publishedBy(),
                        current.publishedAt()));
            }
        }
    }

    @Override
    public synchronized int maxVersion(UUID tenantId, UUID regionId) {
        TreeMap<Integer, PortalConfigVersion> entries = versions.get(key(tenantId, regionId));
        int versionMax = entries == null || entries.isEmpty() ? 0 : entries.lastKey();
        PortalConfig active = configs.get(key(tenantId, regionId));
        return Math.max(versionMax, active == null ? 0 : active.version());
    }

    private static String key(UUID tenantId, UUID regionId) {
        return tenantId + "|" + regionId;
    }
}
