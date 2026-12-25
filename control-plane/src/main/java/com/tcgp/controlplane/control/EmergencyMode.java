package com.tcgp.controlplane.control;

import java.time.Instant;
import java.util.UUID;

/**
 * 应急模式持久化模型（系统设计 §11.4）：只读模式与单区域摘流。
 * 每个租户/模式/作用域唯一一行，版本随启停递增。
 */
public record EmergencyMode(
        UUID modeId,
        UUID tenantId,
        String mode,
        String scope,
        UUID regionId,
        boolean enabled,
        String reason,
        String approvalId,
        String approvedBy,
        String actor,
        Instant createdAt,
        Instant updatedAt,
        int version) {

    public static final UUID GLOBAL_REGION_SENTINEL = new UUID(0L, 0L);
    public static final String MODE_READ_ONLY = "READ_ONLY";
    public static final String MODE_REGION_SHED = "REGION_SHED";
    public static final String SCOPE_GLOBAL = "GLOBAL";
    public static final String SCOPE_REGION = "REGION";

    public boolean global() {
        return SCOPE_GLOBAL.equals(scope);
    }

    public boolean appliesToRegion(UUID targetRegionId) {
        return global() || regionId.equals(targetRegionId);
    }
}
