package com.tcgp.controlplane.governance;

import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** 租户与区域内存仓储：仅用于本地 demo/测试；生产使用 PostgreSQL 仓储。 */
@Component
@ConditionalOnProperty(name = "tcgp.governance.store", havingValue = "memory")
public class InMemoryTenantRegionStore implements TenantRegionStore {

    private final Map<UUID, Tenant> tenants = new LinkedHashMap<>();
    private final Map<String, Region> regions = new LinkedHashMap<>();

    @Override
    public synchronized Optional<Tenant> findTenant(UUID tenantId) {
        return Optional.ofNullable(tenants.get(tenantId));
    }

    @Override
    public synchronized Tenant saveTenant(Tenant tenant) {
        tenants.put(tenant.tenantId(), tenant);
        return tenant;
    }

    @Override
    public synchronized Optional<Region> findRegion(UUID tenantId, UUID regionId) {
        return Optional.ofNullable(regions.get(key(tenantId, regionId)));
    }

    @Override
    public synchronized List<Region> listRegions(UUID tenantId) {
        return regions.values().stream()
                .filter(region -> region.tenantId().equals(tenantId))
                .sorted(Comparator.comparing(Region::name).thenComparing(Region::regionId))
                .toList();
    }

    @Override
    public synchronized Region saveRegion(Region region) {
        regions.put(key(region.tenantId(), region.regionId()), region);
        return region;
    }

    private static String key(UUID tenantId, UUID regionId) {
        return tenantId + "|" + regionId;
    }
}
