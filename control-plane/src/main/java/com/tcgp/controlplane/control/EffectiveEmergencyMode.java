package com.tcgp.controlplane.control;

import java.time.Instant;

/** 应急模式在指定租户/区域的生效摘要。 */
public record EffectiveEmergencyMode(
        boolean active, boolean global, boolean region, Instant updatedAt) {}
