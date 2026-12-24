package com.tcgp.controlplane.audit;

import java.time.Instant;
import java.util.List;
import java.util.UUID;

/**
 * 中心侧区域审计锚点连续性校验结果。
 */
public record RegionAuditAnchorStatus(
        UUID tenantId,
        UUID regionId,
        String chainScope,
        boolean valid,
        List<String> problems,
        String latestAnchorDate,
        String latestRootHash,
        long latestChainLength,
        List<RegionAuditAnchorReport> anchors,
        Instant checkedAt) {

    public RegionAuditAnchorStatus {
        problems = problems == null ? List.of() : List.copyOf(problems);
        anchors = anchors == null ? List.of() : List.copyOf(anchors);
    }
}
