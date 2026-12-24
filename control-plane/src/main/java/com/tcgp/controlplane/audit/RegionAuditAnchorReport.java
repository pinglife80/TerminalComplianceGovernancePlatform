package com.tcgp.controlplane.audit;

import java.time.Instant;
import java.util.UUID;

/**
 * 区域每日审计根哈希锚点摘要；中心只保存摘要与对象校验和，不保存区域审计明细。
 */
public record RegionAuditAnchorReport(
        UUID tenantId,
        UUID regionId,
        String chainScope,
        String anchorDate,
        long chainLength,
        String rootHash,
        String objectKey,
        String objectChecksum,
        String previousAnchorDate,
        String previousRootHash,
        Instant anchoredAt) {}
