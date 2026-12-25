package com.tcgp.controlplane.governance;

import java.time.Instant;
import java.util.List;
import java.util.UUID;

/** 租户治理视图（含同租户区域元数据列表，不含任何设备/审计明细）。 */
public record TenantView(
        UUID tenantId,
        String name,
        String status,
        List<RegionView> regions,
        String createdBy,
        String updatedBy,
        Instant createdAt,
        Instant updatedAt,
        int version) {}
