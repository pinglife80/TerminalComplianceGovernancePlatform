package com.tcgp.controlplane.control;

import java.util.List;
import java.util.UUID;

/** 急停状态响应：当前租户/区域可见的全部开关及生效摘要（含只读模式/单区域摘流当前生效标记）。 */
public record EmergencyStopStatus(
        UUID tenantId,
        UUID regionId,
        List<EmergencyStopView> items,
        EffectiveEmergencyStop effective,
        boolean readOnly,
        boolean regionShed) {}
