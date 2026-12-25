package com.tcgp.controlplane.node;

import java.time.Instant;
import java.util.UUID;

/** 一次性节点注册令牌（仅存哈希，绑定租户/区域并带过期时间）。 */
public record NodeRegistrationToken(
        UUID tokenId,
        UUID tenantId,
        UUID regionId,
        String tokenHash,
        String note,
        String createdBy,
        Instant createdAt,
        Instant expiresAt,
        Instant usedAt,
        String usedByNodeId) {

    public boolean usableAt(Instant now) {
        return usedAt == null && now.isBefore(expiresAt);
    }
}
