package com.tcgp.controlplane.configversion;

import java.time.Instant;
import tools.jackson.databind.JsonNode;

/** 创建配置版本请求（默认 DRAFT 状态，scope 缺省为当前区域）。 */
public record ConfigVersionCreateRequest(
        String type,
        String scope,
        JsonNode content,
        String rolloutMode,
        Integer canaryPercent,
        Instant effectiveFrom,
        Instant effectiveUntil) {}
