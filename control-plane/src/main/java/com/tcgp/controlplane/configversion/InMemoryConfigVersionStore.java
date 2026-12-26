package com.tcgp.controlplane.configversion;

import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** 配置版本内存仓储：仅用于本地 demo/测试；生产使用 PostgreSQL 仓储。 */
@Component
@ConditionalOnProperty(name = "tcgp.config-version.store", havingValue = "memory")
public class InMemoryConfigVersionStore implements ConfigVersionStore {

    private final Map<UUID, ConfigVersion> configs = new LinkedHashMap<>();
    private final Map<String, ConfigRegionState> regionStates = new LinkedHashMap<>();

    @Override
    public synchronized List<ConfigVersion> list(
            UUID tenantId,
            UUID regionId,
            String type,
            String scope,
            String status,
            int limit,
            int offset) {
        return filtered(tenantId, regionId, type, scope, status)
                .sorted(Comparator.comparing(ConfigVersion::type)
                        .thenComparing(ConfigVersion::scope)
                        .thenComparing(ConfigVersion::version, Comparator.reverseOrder()))
                .skip(offset)
                .limit(limit)
                .toList();
    }

    @Override
    public synchronized long count(
            UUID tenantId, UUID regionId, String type, String scope, String status) {
        return filtered(tenantId, regionId, type, scope, status).count();
    }

    @Override
    public synchronized Optional<ConfigVersion> find(
            UUID tenantId, UUID regionId, UUID configId) {
        return Optional.ofNullable(configs.get(configId))
                .filter(item -> item.tenantId().equals(tenantId) && item.regionId().equals(regionId));
    }

    @Override
    public synchronized int maxVersion(UUID tenantId, String type, String scope) {
        return configs.values().stream()
                .filter(item -> item.tenantId().equals(tenantId)
                        && item.type().equals(type)
                        && item.scope().equals(scope))
                .mapToInt(ConfigVersion::version)
                .max()
                .orElse(0);
    }

    @Override
    public synchronized ConfigVersion save(ConfigVersion config) {
        for (ConfigVersion existing : configs.values()) {
            if (!existing.configId().equals(config.configId())
                    && existing.tenantId().equals(config.tenantId())
                    && existing.type().equals(config.type())
                    && existing.scope().equals(config.scope())
                    && existing.version() == config.version()) {
                throw new ConfigVersionConflictException(
                        "配置版本已存在：" + config.type() + "/" + config.scope()
                                + "/v" + config.version());
            }
        }
        configs.put(config.configId(), config);
        return config;
    }

    @Override
    public synchronized List<ConfigVersion> latestPublished(UUID tenantId, UUID regionId) {
        Map<String, ConfigVersion> latest = new LinkedHashMap<>();
        configs.values().stream()
                .filter(item -> item.tenantId().equals(tenantId)
                        && item.regionId().equals(regionId)
                        && "PUBLISHED".equals(item.status()))
                .sorted(Comparator.comparing(ConfigVersion::type)
                        .thenComparing(ConfigVersion::scope)
                        .thenComparing(ConfigVersion::version))
                .forEach(item -> latest.put(item.type() + "|" + item.scope(), item));
        return latest.values().stream()
                .sorted(Comparator.comparing(ConfigVersion::type)
                        .thenComparing(ConfigVersion::scope))
                .toList();
    }

    @Override
    public synchronized void saveRegionState(ConfigRegionState state) {
        regionStates.put(
                state.tenantId() + "|" + state.regionId() + "|" + state.type() + "|" + state.scope(),
                state);
    }

    @Override
    public synchronized List<ConfigRegionState> listRegionStates(UUID tenantId, UUID regionId) {
        return regionStates.values().stream()
                .filter(item -> item.tenantId().equals(tenantId) && item.regionId().equals(regionId))
                .sorted(Comparator.comparing(ConfigRegionState::type)
                        .thenComparing(ConfigRegionState::scope))
                .toList();
    }

    private java.util.stream.Stream<ConfigVersion> filtered(
            UUID tenantId, UUID regionId, String type, String scope, String status) {
        return configs.values().stream()
                .filter(item -> item.tenantId().equals(tenantId)
                        && item.regionId().equals(regionId))
                .filter(item -> type == null || item.type().equals(type))
                .filter(item -> scope == null || item.scope().equals(scope))
                .filter(item -> status == null || item.status().equals(status));
    }
}
