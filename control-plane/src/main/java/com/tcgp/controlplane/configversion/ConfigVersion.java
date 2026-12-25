package com.tcgp.controlplane.configversion;

import java.time.Instant;
import java.util.UUID;
import tools.jackson.databind.JsonNode;

/**
 * 版本化配置记录（FR-GOV-05、系统设计 §5.11/§6.2）：
 * 类型 + 范围下版本号单调递增，保存规范化校验和、内容引用、下发模式与发布轨迹。
 */
public record ConfigVersion(
        UUID configId,
        UUID tenantId,
        UUID regionId,
        String type,
        String scope,
        int version,
        String checksum,
        String contentRef,
        JsonNode content,
        String rolloutMode,
        Integer canaryPercent,
        Instant effectiveFrom,
        Instant effectiveUntil,
        String status,
        String createdBy,
        String publishedBy,
        Instant publishedAt,
        Instant createdAt,
        Instant updatedAt) {}
