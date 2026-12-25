package com.tcgp.controlplane.governance;

import java.time.Instant;
import java.util.UUID;

/** 租户治理元数据（FR-GOV-01、系统设计 §5.11/§6.2）。 */
public record Tenant(
        UUID tenantId,
        String name,
        String status,
        String createdBy,
        String updatedBy,
        Instant createdAt,
        Instant updatedAt,
        int version) {}
