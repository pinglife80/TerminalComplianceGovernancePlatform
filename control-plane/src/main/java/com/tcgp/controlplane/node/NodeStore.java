package com.tcgp.controlplane.node;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

/** 节点与一次性注册令牌仓储抽象：PostgreSQL 为生产实现，内存实现仅用于本地 demo/测试。 */
public interface NodeStore {

    Node saveNode(Node node);

    Optional<Node> findNode(UUID tenantId, String nodeId);

    Optional<Node> findByTokenHash(String tokenHash);

    List<Node> listNodes(UUID tenantId, UUID regionId, String status, int offset, int limit);

    long countNodes(UUID tenantId, UUID regionId, String status);

    NodeRegistrationToken saveToken(NodeRegistrationToken token);

    Optional<NodeRegistrationToken> findTokenByHash(String tokenHash);

    /** 原子消费一次性注册令牌：仅未使用且未过期时成功。 */
    boolean claimToken(UUID tokenId, java.time.Instant usedAt, String usedByNodeId);
}
