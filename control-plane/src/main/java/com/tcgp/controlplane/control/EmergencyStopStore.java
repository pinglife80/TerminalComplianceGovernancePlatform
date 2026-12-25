package com.tcgp.controlplane.control;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

/** 急停开关仓储抽象：PostgreSQL 为生产实现，内存实现仅用于本地 demo/测试。 */
public interface EmergencyStopStore {

    Optional<EmergencyStop> findByScope(
            UUID tenantId, String scope, UUID regionId, String deviceGroup);

    List<EmergencyStop> listForRegion(UUID tenantId, UUID regionId);

    EmergencyStop save(EmergencyStop stop);
}
