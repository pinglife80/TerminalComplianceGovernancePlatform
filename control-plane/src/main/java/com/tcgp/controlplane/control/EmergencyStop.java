package com.tcgp.controlplane.control;

import java.time.Instant;
import java.util.UUID;

/** 急停开关持久化模型：每个租户/作用域唯一一行，版本随启停递增。 */
public record EmergencyStop(
        UUID stopId,
        UUID tenantId,
        String scope,
        UUID regionId,
        String deviceGroup,
        boolean enabled,
        String reason,
        String approvalId,
        String approvedBy,
        String actor,
        Instant createdAt,
        Instant updatedAt,
        int version) {

    public static final UUID GLOBAL_REGION_SENTINEL = new UUID(0L, 0L);
    public static final String SCOPE_GLOBAL = "GLOBAL";
    public static final String SCOPE_REGION = "REGION";
    public static final String SCOPE_DEVICE_GROUP = "DEVICE_GROUP";

    public boolean global() {
        return SCOPE_GLOBAL.equals(scope);
    }

    public boolean appliesToRegion(UUID targetRegionId) {
        return global() || regionId.equals(targetRegionId);
    }
}
