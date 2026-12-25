package com.tcgp.controlplane.control;

import java.time.Instant;
import java.util.UUID;

/** 应急模式对外视图。 */
public record EmergencyModeView(
        UUID modeId,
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

    public static EmergencyModeView from(EmergencyMode mode) {
        return new EmergencyModeView(
                mode.modeId(),
                mode.mode(),
                mode.scope(),
                mode.regionId(),
                mode.enabled(),
                mode.reason(),
                mode.approvalId(),
                mode.approvedBy(),
                mode.actor(),
                mode.createdAt(),
                mode.updatedAt(),
                mode.version());
    }
}
