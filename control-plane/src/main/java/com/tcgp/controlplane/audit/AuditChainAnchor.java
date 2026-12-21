package com.tcgp.controlplane.audit;

import java.util.UUID;

/**
 * 独立于审计记录保存的最小链锚点，用于识别首部、尾部及整链删除。
 */
public record AuditChainAnchor(
        UUID tenantId,
        UUID regionId,
        String chainScope,
        Long headSeqNo,
        String headHash,
        long expectedLength,
        Long tailSeqNo,
        String tailHash) {
}
