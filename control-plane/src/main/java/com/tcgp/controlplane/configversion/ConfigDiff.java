package com.tcgp.controlplane.configversion;

import java.time.Instant;
import java.util.UUID;

/** 配置期望版本与区域实际版本/灰度摘要对账结果（FR-GOV-05）。 */
public record ConfigDiff(
        UUID configId,
        String type,
        String scope,
        int desiredVersion,
        Integer actualVersion,
        String desiredChecksum,
        String actualChecksum,
        boolean inSync,
        String rolloutMode,
        Integer canaryPercent,
        String actualRolloutSummary,
        Instant reportedAt) {}
