package com.tcgp.controlplane.governance;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

/** 租户与区域治理元数据仓储。 */
public interface TenantRegionStore {

    Optional<Tenant> findTenant(UUID tenantId);

    Tenant saveTenant(Tenant tenant);

    Optional<Region> findRegion(UUID tenantId, UUID regionId);

    List<Region> listRegions(UUID tenantId);

    Region saveRegion(Region region);
}
