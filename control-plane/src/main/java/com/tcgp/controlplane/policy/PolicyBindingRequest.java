package com.tcgp.controlplane.policy;

import java.time.Instant;

/** 策略绑定请求；regionId 省略时取当前上下文区域。 */
public record PolicyBindingRequest(
        String regionId, String deviceGroup, Instant effectiveFrom, Instant effectiveUntil) {}
