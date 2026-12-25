package com.tcgp.controlplane.governance;

import java.time.Instant;
import java.util.UUID;

/**
 * 区域治理元数据（FR-GOV-01、系统设计 §5.11/§6.2）：时区、数据留存天数、跨境策略与启停状态。
 */
public record Region(
        UUID tenantId,
        UUID regionId,
        String name,
        String timezone,
        int dataRetentionDays,
        String crossBorderPolicy,
        String status,
        String createdBy,
        String updatedBy,
        Instant createdAt,
        Instant updatedAt,
        int version) {}
