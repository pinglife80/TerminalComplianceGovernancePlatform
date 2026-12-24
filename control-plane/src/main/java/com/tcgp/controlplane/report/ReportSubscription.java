package com.tcgp.controlplane.report;

import java.time.Instant;
import java.util.UUID;

/** 报表订阅配置（M3-08）：按租户/区域隔离，可定时投递聚合报表。 */
public record ReportSubscription(
        String subscriptionId,
        UUID tenantId,
        UUID regionId,
        String name,
        String schedule,
        String timezone,
        String ruleId,
        String channel,
        String target,
        boolean enabled,
        String createdBy,
        String updatedBy,
        Instant createdAt,
        Instant updatedAt,
        Instant nextRunAt,
        Instant lastRunAt,
        String lastRunStatus,
        int version) {}
