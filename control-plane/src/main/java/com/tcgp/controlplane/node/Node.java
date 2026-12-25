package com.tcgp.controlplane.node;

import java.time.Instant;
import java.util.Map;
import java.util.UUID;

/** 节点注册与生命周期模型：节点密钥仅以 SHA-256 哈希形式保存。 */
public record Node(
        UUID tenantId,
        String nodeId,
        String name,
        String role,
        UUID regionId,
        String agentVersion,
        String status,
        String tokenHash,
        Map<String, Object> capacity,
        String targetVersion,
        String drainReason,
        String drainRequestedBy,
        Instant drainRequestedAt,
        String upgradeRequestedBy,
        Instant upgradeRequestedAt,
        Instant registeredAt,
        Instant lastHeartbeatAt,
        Instant updatedAt,
        int revision) {

    public static final String STATUS_PENDING = "PENDING";
    public static final String STATUS_ONLINE = "ONLINE";
    public static final String STATUS_DRAINING = "DRAINING";
    public static final String STATUS_DRAINED = "DRAINED";
    public static final String STATUS_UPGRADING = "UPGRADING";
    public static final String STATUS_REVOKED = "REVOKED";
}
