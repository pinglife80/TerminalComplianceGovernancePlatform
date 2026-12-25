package com.tcgp.controlplane.control;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

/** 只读模式/单区域摘流持久化抽象。 */
public interface EmergencyModeStore {

    Optional<EmergencyMode> findByScope(
            UUID tenantId, String mode, String scope, UUID regionId);

    List<EmergencyMode> listForRegion(UUID tenantId, UUID regionId);

    EmergencyMode save(EmergencyMode mode);
}
