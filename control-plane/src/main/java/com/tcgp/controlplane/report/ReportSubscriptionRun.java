package com.tcgp.controlplane.report;

import com.tcgp.controlplane.bff.DataPlaneClient.ReportMetrics;
import java.time.Instant;
import java.util.UUID;

/** 报表订阅投递运行记录：记录尝试次数、失败摘要与聚合指标快照，不含明细。 */
public record ReportSubscriptionRun(
        String runId,
        String subscriptionId,
        UUID tenantId,
        UUID regionId,
        String trigger,
        String status,
        int attempt,
        int maxAttempts,
        Instant nextAttemptAt,
        Instant from,
        Instant to,
        String timezone,
        Instant capturedAt,
        Instant completedAt,
        String lastError,
        ReportMetrics summary,
        String createdBy,
        Instant createdAt,
        Instant updatedAt) {}
