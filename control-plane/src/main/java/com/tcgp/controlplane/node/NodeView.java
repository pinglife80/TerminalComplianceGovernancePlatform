package com.tcgp.controlplane.node;

import java.time.Instant;
import java.util.Map;
import java.util.UUID;

/** 节点对外视图：不包含节点密钥哈希，附带由最近心跳派生的健康状态。 */
public record NodeView(
        UUID tenantId,
        String nodeId,
        String name,
        String role,
        UUID regionId,
        String agentVersion,
        String status,
        String health,
        String targetVersion,
        Map<String, Object> capacity,
        String drainReason,
        String drainRequestedBy,
        Instant drainRequestedAt,
        String upgradeRequestedBy,
        Instant upgradeRequestedAt,
        Instant registeredAt,
        Instant lastHeartbeatAt,
        Instant updatedAt,
        int revision) {

    public static NodeView from(Node node, String health) {
        return new NodeView(
                node.tenantId(),
                node.nodeId(),
                node.name(),
                node.role(),
                node.regionId(),
                node.agentVersion(),
                node.status(),
                health,
                node.targetVersion(),
                node.capacity(),
                node.drainReason(),
                node.drainRequestedBy(),
                node.drainRequestedAt(),
                node.upgradeRequestedBy(),
                node.upgradeRequestedAt(),
                node.registeredAt(),
                node.lastHeartbeatAt(),
                node.updatedAt(),
                node.revision());
    }
}
