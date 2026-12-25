package com.tcgp.controlplane.policy;

import java.time.Instant;
import java.util.UUID;

/** 策略期望版本与区域实际版本对账差异（FR-GOV-05）。 */
public record PolicyDiff(
        UUID policyId,
        String name,
        String deviceGroup,
        int desiredVersion,
        Integer actualVersion,
        boolean inSync,
        String status,
        Instant updatedAt) {}
