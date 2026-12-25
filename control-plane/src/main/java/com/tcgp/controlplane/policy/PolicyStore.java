package com.tcgp.controlplane.policy;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

/** 策略仓储抽象：PostgreSQL 为生产实现，内存实现仅用于本地 demo/测试。 */
public interface PolicyStore {

    Policy save(Policy policy);

    Optional<Policy> findById(UUID tenantId, UUID policyId);

    List<Policy> listByRegion(UUID tenantId, UUID regionId, String status, long offset, int limit);

    long countByRegion(UUID tenantId, UUID regionId, String status);

    List<Policy> listActiveByRegion(UUID tenantId, UUID regionId);

    List<PolicyVersion> listVersions(UUID tenantId, UUID policyId);

    PolicyVersion findVersion(UUID tenantId, UUID policyId, int version);

    void saveRegionState(PolicyRegionState state);

    List<PolicyRegionState> listRegionStates(UUID tenantId, UUID regionId);

    Optional<PolicyRegionState> findRegionState(
            UUID tenantId, UUID regionId, UUID policyId, String deviceGroup);
}
