package com.tcgp.controlplane.portal;

import com.tcgp.controlplane.portal.PortalModels.PortalConfig;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** 门户配置内存仓储：仅用于本地 demo/测试；生产使用 PostgreSQL 仓储。 */
@Component
@ConditionalOnProperty(name = "tcgp.portal.store", havingValue = "memory")
public class InMemoryPortalConfigStore implements PortalConfigStore {

    private final Map<String, PortalConfig> configs = new LinkedHashMap<>();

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

    private static String key(UUID tenantId, UUID regionId) {
        return tenantId + "|" + regionId;
    }
}
