package com.tcgp.controlplane.control;

import java.time.Instant;
import java.util.UUID;

/** 急停开关对外视图：不包含内部审批凭据以外字段，仅返回当前租户租户内作用域。 */
public record EmergencyStopView(
        UUID stopId,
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

    public static EmergencyStopView from(EmergencyStop stop) {
        return new EmergencyStopView(
                stop.stopId(),
                stop.scope(),
                stop.regionId(),
                stop.deviceGroup(),
                stop.enabled(),
                stop.reason(),
                stop.approvalId(),
                stop.approvedBy(),
                stop.actor(),
                stop.createdAt(),
                stop.updatedAt(),
                stop.version());
    }
}
