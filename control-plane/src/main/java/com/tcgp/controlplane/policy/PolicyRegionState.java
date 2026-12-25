package com.tcgp.controlplane.policy;

import java.time.Instant;
import java.util.UUID;

/** 区域数据面实际生效策略版本（FR-GOV-05 对账）。 */
public record PolicyRegionState(
        UUID tenantId,
        UUID regionId,
        UUID policyId,
        String deviceGroup,
        int version,
        Instant reportedAt) {}
