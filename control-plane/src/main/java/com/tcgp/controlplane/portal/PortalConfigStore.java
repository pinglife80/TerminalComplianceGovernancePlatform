package com.tcgp.controlplane.portal;

import com.tcgp.controlplane.portal.PortalModels.PortalConfig;
import com.tcgp.controlplane.portal.PortalModels.PortalConfigVersion;
import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;

/** 门户配置仓储（租户/区域 RLS 隔离）：当前生效配置与草稿/发布/回滚版本记录。 */
public interface PortalConfigStore {

    void scope(UUID tenantId, UUID regionId);

    Optional<PortalConfig> find(UUID tenantId, UUID regionId);

    PortalConfig save(PortalConfig config);

    List<PortalConfigVersion> listVersions(UUID tenantId, UUID regionId);

    Optional<PortalConfigVersion> findVersion(UUID tenantId, UUID regionId, int version);

    PortalConfigVersion saveVersion(PortalConfigVersion version);

    void updateVersionStatus(
            UUID tenantId,
            UUID regionId,
            int version,
            String status,
            String publishedBy,
            Instant publishedAt);

    void supersedePublishedVersions(UUID tenantId, UUID regionId, int exceptVersion);

    int maxVersion(UUID tenantId, UUID regionId);
}
