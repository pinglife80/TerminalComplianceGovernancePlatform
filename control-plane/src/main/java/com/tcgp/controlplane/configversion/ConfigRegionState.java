package com.tcgp.controlplane.configversion;

import java.time.Instant;
import java.util.UUID;

/** 区域实际生效配置版本与灰度进度（FR-GOV-05 对账）。 */
public record ConfigRegionState(
        UUID tenantId,
        UUID regionId,
        UUID configId,
        String type,
        String scope,
        int version,
        String checksum,
        String rolloutMode,
        Integer canaryPercent,
        String rolloutSummary,
        Instant reportedAt) {}
