package com.tcgp.controlplane.control;

import java.time.Instant;
import java.util.List;
import java.util.UUID;

/** 当前数据域生效的急停摘要：供门户展示与数据面同步判断。 */
public record EffectiveEmergencyStop(
        UUID tenantId,
        UUID regionId,
        boolean stopped,
        boolean global,
        boolean region,
        List<String> deviceGroups,
        Instant updatedAt) {}
