package com.tcgp.controlplane.configversion;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

/** 配置版本仓储（按当前租户/区域隔离，版本号在类型+范围内单调递增）。 */
public interface ConfigVersionStore {

    List<ConfigVersion> list(
            UUID tenantId,
            UUID regionId,
            String type,
            String scope,
            String status,
            int limit,
            int offset);

    long count(
            UUID tenantId,
            UUID regionId,
            String type,
            String scope,
            String status);

    Optional<ConfigVersion> find(UUID tenantId, UUID regionId, UUID configId);

    int maxVersion(UUID tenantId, String type, String scope);

    ConfigVersion save(ConfigVersion config);

    List<ConfigVersion> latestPublished(UUID tenantId, UUID regionId);

    void saveRegionState(ConfigRegionState state);

    List<ConfigRegionState> listRegionStates(UUID tenantId, UUID regionId);
}
