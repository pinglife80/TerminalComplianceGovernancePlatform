package com.tcgp.controlplane.control;

import java.util.List;
import java.util.UUID;

/** 应急模式状态响应：当前租户/区域可见的模式开关及生效摘要。 */
public record EmergencyModeStatus(
        UUID tenantId,
        UUID regionId,
        String mode,
        List<EmergencyModeView> items,
        EffectiveEmergencyMode effective) {}
