package com.tcgp.controlplane.portal;

import com.tcgp.controlplane.portal.PortalModels.PortalConfig;
import java.util.Optional;
import java.util.UUID;

/** 门户配置仓储（租户/区域 RLS 隔离）。 */
public interface PortalConfigStore {

    void scope(UUID tenantId, UUID regionId);

    Optional<PortalConfig> find(UUID tenantId, UUID regionId);

    PortalConfig save(PortalConfig config);
}
