package com.tcgp.controlplane.policy;

import java.time.Instant;
import java.util.UUID;

/** 策略绑定：区域、设备组（* 为全部）与生效窗口。 */
public record PolicyBinding(
        UUID regionId, String deviceGroup, Instant effectiveFrom, Instant effectiveUntil) {}
