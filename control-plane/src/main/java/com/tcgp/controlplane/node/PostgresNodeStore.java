package com.tcgp.controlplane.node;

import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Component;
import tools.jackson.databind.ObjectMapper;

/** 控制面 PostgreSQL 节点与一次性注册令牌仓储（V10 迁移）。 */
@Component
@ConditionalOnProperty(
        name = "tcgp.node.store",
        havingValue = "postgres",
        matchIfMissing = true)
public class PostgresNodeStore implements NodeStore {

    private static final String NODE_COLUMNS = """
            tenant_id, node_id, name, role, region_id, agent_version, status, token_hash, capacity,
            target_version, drain_reason, drain_requested_by, drain_requested_at,
            upgrade_requested_by, upgrade_requested_at, registered_at, last_heartbeat_at,
            updated_at, revision
            """;
    private static final String TOKEN_COLUMNS = """
            token_id, tenant_id, region_id, token_hash, note, created_by, created_at,
            expires_at, used_at, used_by_node_id
            """;

    private final JdbcTemplate jdbc;
    private final ObjectMapper objectMapper;

    public PostgresNodeStore(JdbcTemplate jdbc, ObjectMapper objectMapper) {
        this.jdbc = jdbc;
        this.objectMapper = objectMapper;
    }

    @Override
    public Node saveNode(Node node) {
        jdbc.update(
                """
                INSERT INTO node (
                    tenant_id, node_id, name, role, region_id, agent_version, status, token_hash,
                    capacity, target_version, drain_reason, drain_requested_by, drain_requested_at,
                    upgrade_requested_by, upgrade_requested_at, registered_at, last_heartbeat_at,
                    updated_at, revision)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT (tenant_id, node_id) DO UPDATE SET
                    name = EXCLUDED.name,
                    role = EXCLUDED.role,
                    region_id = EXCLUDED.region_id,
                    agent_version = EXCLUDED.agent_version,
                    status = EXCLUDED.status,
                    token_hash = EXCLUDED.token_hash,
                    capacity = EXCLUDED.capacity,
                    target_version = EXCLUDED.target_version,
                    drain_reason = EXCLUDED.drain_reason,
                    drain_requested_by = EXCLUDED.drain_requested_by,
                    drain_requested_at = EXCLUDED.drain_requested_at,
                    upgrade_requested_by = EXCLUDED.upgrade_requested_by,
                    upgrade_requested_at = EXCLUDED.upgrade_requested_at,
                    registered_at = EXCLUDED.registered_at,
                    last_heartbeat_at = EXCLUDED.last_heartbeat_at,
                    updated_at = EXCLUDED.updated_at,
                    revision = EXCLUDED.revision
                """,
                node.tenantId(),
                node.nodeId(),
                node.name(),
                node.role(),
                node.regionId(),
                node.agentVersion(),
                node.status(),
                node.tokenHash(),
                writeCapacity(node.capacity()),
                node.targetVersion(),
                node.drainReason(),
                node.drainRequestedBy(),
                timestampOf(node.drainRequestedAt()),
                node.upgradeRequestedBy(),
                timestampOf(node.upgradeRequestedAt()),
                Timestamp.from(node.registeredAt()),
                timestampOf(node.lastHeartbeatAt()),
                Timestamp.from(node.updatedAt()),
                node.revision());
        return node;
    }

    @Override
    public Optional<Node> findNode(UUID tenantId, String nodeId) {
        List<Node> rows = jdbc.query(
                "SELECT " + NODE_COLUMNS + " FROM node WHERE tenant_id = ? AND node_id = ?",
                this::mapNode,
                tenantId,
                nodeId);
        return rows.stream().findFirst();
    }

    @Override
    public Optional<Node> findByTokenHash(String tokenHash) {
        List<Node> rows = jdbc.query(
                "SELECT " + NODE_COLUMNS + " FROM node WHERE token_hash = ?",
                this::mapNode,
                tokenHash);
        return rows.stream().findFirst();
    }

    @Override
    public List<Node> listNodes(
            UUID tenantId, UUID regionId, String status, int offset, int limit) {
        StringBuilder sql = new StringBuilder(
                "SELECT " + NODE_COLUMNS + " FROM node WHERE tenant_id = ? AND region_id = ?");
        java.util.List<Object> args = new java.util.ArrayList<>();
        args.add(tenantId);
        args.add(regionId);
        if (status != null) {
            sql.append(" AND status = ?");
            args.add(status);
        }
        sql.append(" ORDER BY node_id LIMIT ? OFFSET ?");
        args.add(limit);
        args.add(offset);
        return jdbc.query(sql.toString(), this::mapNode, args.toArray());
    }

    @Override
    public long countNodes(UUID tenantId, UUID regionId, String status) {
        StringBuilder sql = new StringBuilder(
                "SELECT count(*) FROM node WHERE tenant_id = ? AND region_id = ?");
        java.util.List<Object> args = new java.util.ArrayList<>();
        args.add(tenantId);
        args.add(regionId);
        if (status != null) {
            sql.append(" AND status = ?");
            args.add(status);
        }
        Long count = jdbc.queryForObject(sql.toString(), Long.class, args.toArray());
        return count == null ? 0 : count;
    }

    @Override
    public NodeRegistrationToken saveToken(NodeRegistrationToken token) {
        jdbc.update(
                """
                INSERT INTO node_registration_token (
                    token_id, tenant_id, region_id, token_hash, note, created_by, created_at,
                    expires_at, used_at, used_by_node_id)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT (token_id) DO UPDATE SET
                    used_at = EXCLUDED.used_at,
                    used_by_node_id = EXCLUDED.used_by_node_id
                """,
                token.tokenId(),
                token.tenantId(),
                token.regionId(),
                token.tokenHash(),
                token.note(),
                token.createdBy(),
                Timestamp.from(token.createdAt()),
                Timestamp.from(token.expiresAt()),
                timestampOf(token.usedAt()),
                token.usedByNodeId());
        return token;
    }

    @Override
    public Optional<NodeRegistrationToken> findTokenByHash(String tokenHash) {
        List<NodeRegistrationToken> rows = jdbc.query(
                "SELECT " + TOKEN_COLUMNS + " FROM node_registration_token WHERE token_hash = ?",
                this::mapToken,
                tokenHash);
        return rows.stream().findFirst();
    }

    @Override
    public boolean claimToken(UUID tokenId, Instant usedAt, String usedByNodeId) {
        int updated = jdbc.update(
                """
                UPDATE node_registration_token
                SET used_at = ?, used_by_node_id = ?
                WHERE token_id = ? AND used_at IS NULL AND expires_at > ?
                """,
                Timestamp.from(usedAt),
                usedByNodeId,
                tokenId,
                Timestamp.from(usedAt));
        return updated > 0;
    }

    private Node mapNode(ResultSet rs, int rowNum) throws SQLException {
        return new Node(
                rs.getObject("tenant_id", UUID.class),
                rs.getString("node_id"),
                rs.getString("name"),
                rs.getString("role"),
                rs.getObject("region_id", UUID.class),
                rs.getString("agent_version"),
                rs.getString("status"),
                rs.getString("token_hash"),
                readCapacity(rs.getString("capacity")),
                rs.getString("target_version"),
                rs.getString("drain_reason"),
                rs.getString("drain_requested_by"),
                instantOf(rs.getTimestamp("drain_requested_at")),
                rs.getString("upgrade_requested_by"),
                instantOf(rs.getTimestamp("upgrade_requested_at")),
                instantOf(rs.getTimestamp("registered_at")),
                instantOf(rs.getTimestamp("last_heartbeat_at")),
                instantOf(rs.getTimestamp("updated_at")),
                rs.getInt("revision"));
    }

    private NodeRegistrationToken mapToken(ResultSet rs, int rowNum) throws SQLException {
        return new NodeRegistrationToken(
                rs.getObject("token_id", UUID.class),
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("token_hash"),
                rs.getString("note"),
                rs.getString("created_by"),
                instantOf(rs.getTimestamp("created_at")),
                instantOf(rs.getTimestamp("expires_at")),
                instantOf(rs.getTimestamp("used_at")),
                rs.getString("used_by_node_id"));
    }

    private String writeCapacity(Map<String, Object> capacity) {
        try {
            return objectMapper.writeValueAsString(capacity == null ? Map.of() : capacity);
        } catch (RuntimeException ex) {
            throw new IllegalStateException("节点容量无法序列化", ex);
        }
    }

    @SuppressWarnings("unchecked")
    private Map<String, Object> readCapacity(String raw) {
        if (raw == null || raw.isBlank()) {
            return Map.of();
        }
        try {
            return objectMapper.readValue(raw, Map.class);
        } catch (RuntimeException ex) {
            return Map.of();
        }
    }

    private static Instant instantOf(Timestamp timestamp) {
        return timestamp == null ? null : timestamp.toInstant();
    }

    private static Timestamp timestampOf(Instant instant) {
        return instant == null ? null : Timestamp.from(instant);
    }
}
