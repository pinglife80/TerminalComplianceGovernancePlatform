package com.tcgp.controlplane.node;

import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** 节点内存仓储：仅用于本地 demo/测试；生产使用 PostgreSQL 仓储。 */
@Component
@ConditionalOnProperty(name = "tcgp.node.store", havingValue = "memory")
public class InMemoryNodeStore implements NodeStore {

    private final Map<String, Node> nodes = new LinkedHashMap<>();
    private final Map<UUID, NodeRegistrationToken> tokens = new LinkedHashMap<>();

    @Override
    public synchronized Node saveNode(Node node) {
        nodes.put(node.tenantId() + "|" + node.nodeId(), node);
        return node;
    }

    @Override
    public synchronized Optional<Node> findNode(UUID tenantId, String nodeId) {
        return Optional.ofNullable(nodes.get(tenantId + "|" + nodeId));
    }

    @Override
    public synchronized Optional<Node> findByTokenHash(String tokenHash) {
        return nodes.values().stream()
                .filter(node -> node.tokenHash().equals(tokenHash))
                .findFirst();
    }

    @Override
    public synchronized List<Node> listNodes(
            UUID tenantId, UUID regionId, String status, int offset, int limit) {
        return nodes.values().stream()
                .filter(node -> node.tenantId().equals(tenantId))
                .filter(node -> node.regionId().equals(regionId))
                .filter(node -> status == null || status.equals(node.status()))
                .sorted(Comparator.comparing(Node::nodeId))
                .skip(offset)
                .limit(limit)
                .toList();
    }

    @Override
    public synchronized long countNodes(UUID tenantId, UUID regionId, String status) {
        return nodes.values().stream()
                .filter(node -> node.tenantId().equals(tenantId))
                .filter(node -> node.regionId().equals(regionId))
                .filter(node -> status == null || status.equals(node.status()))
                .count();
    }

    @Override
    public synchronized NodeRegistrationToken saveToken(NodeRegistrationToken token) {
        tokens.put(token.tokenId(), token);
        return token;
    }

    @Override
    public synchronized Optional<NodeRegistrationToken> findTokenByHash(String tokenHash) {
        return tokens.values().stream()
                .filter(token -> token.tokenHash().equals(tokenHash))
                .findFirst();
    }

    @Override
    public synchronized boolean claimToken(
            UUID tokenId, java.time.Instant usedAt, String usedByNodeId) {
        NodeRegistrationToken token = tokens.get(tokenId);
        if (token == null || !token.usableAt(usedAt)) {
            return false;
        }
        tokens.put(tokenId, new NodeRegistrationToken(
                token.tokenId(),
                token.tenantId(),
                token.regionId(),
                token.tokenHash(),
                token.note(),
                token.createdBy(),
                token.createdAt(),
                token.expiresAt(),
                usedAt,
                usedByNodeId));
        return true;
    }
}
