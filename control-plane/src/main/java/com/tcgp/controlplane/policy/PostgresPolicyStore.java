package com.tcgp.controlplane.policy;

import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Component;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.support.TransactionTemplate;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

/** 控制面 PostgreSQL 策略与绑定仓储（V8 迁移）。 */
@Component
@ConditionalOnProperty(
        name = "tcgp.policy.store",
        havingValue = "postgres",
        matchIfMissing = true)
public class PostgresPolicyStore implements PolicyStore {

    private static final String COLUMNS = """
            policy_id, tenant_id, name, description, priority, action_type, action_target,
            require_approval, match_rule_ids, match_risk_levels, status, version,
            created_by, updated_by, created_at, updated_at
            """;

    private final JdbcTemplate jdbc;
    private final TransactionTemplate transactions;
    private final ObjectMapper objectMapper;

    public PostgresPolicyStore(
            JdbcTemplate jdbc, PlatformTransactionManager transactionManager, ObjectMapper objectMapper) {
        this.jdbc = jdbc;
        this.transactions = new TransactionTemplate(transactionManager);
        this.objectMapper = objectMapper;
    }

    @Override
    public Policy save(Policy policy) {
        return transactions.execute(status -> {
            jdbc.update(
                    """
                    INSERT INTO policy (
                        policy_id, tenant_id, name, description, priority, action_type, action_target,
                        require_approval, match_rule_ids, match_risk_levels, status, version,
                        created_by, updated_by, created_at, updated_at)
                    VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?::jsonb, ?, ?, ?, ?, ?, ?)
                    ON CONFLICT (policy_id) DO UPDATE SET
                        name = EXCLUDED.name,
                        description = EXCLUDED.description,
                        priority = EXCLUDED.priority,
                        action_type = EXCLUDED.action_type,
                        action_target = EXCLUDED.action_target,
                        require_approval = EXCLUDED.require_approval,
                        match_rule_ids = EXCLUDED.match_rule_ids,
                        match_risk_levels = EXCLUDED.match_risk_levels,
                        status = EXCLUDED.status,
                        version = EXCLUDED.version,
                        updated_by = EXCLUDED.updated_by,
                        updated_at = EXCLUDED.updated_at
                    """,
                    policy.policyId(),
                    policy.tenantId(),
                    policy.name(),
                    policy.description() == null ? "" : policy.description(),
                    policy.priority(),
                    policy.actionType(),
                    policy.actionTarget() == null ? "" : policy.actionTarget(),
                    policy.requireApproval(),
                    writeList(policy.matchRuleIds()),
                    writeList(policy.matchRiskLevels()),
                    policy.status(),
                    policy.version(),
                    policy.createdBy(),
                    policy.updatedBy(),
                    Timestamp.from(policy.createdAt()),
                    Timestamp.from(policy.updatedAt()));
            jdbc.update(
                    "DELETE FROM policy_binding WHERE tenant_id = ? AND policy_id = ?",
                    policy.tenantId(),
                    policy.policyId());
            for (PolicyBinding binding : policy.bindings()) {
                jdbc.update(
                        """
                        INSERT INTO policy_binding (
                            tenant_id, policy_id, region_id, device_group, effective_from, effective_until)
                        VALUES (?, ?, ?, ?, ?, ?)
                        """,
                        policy.tenantId(),
                        policy.policyId(),
                        binding.regionId(),
                        binding.deviceGroup(),
                        timestampOf(binding.effectiveFrom()),
                        timestampOf(binding.effectiveUntil()));
            }
            return policy;
        });
    }

    @Override
    public Optional<Policy> findById(UUID tenantId, UUID policyId) {
        List<Policy> policies = jdbc.query(
                "SELECT " + COLUMNS + " FROM policy WHERE tenant_id = ? AND policy_id = ?",
                mapper(),
                tenantId,
                policyId);
        return policies.stream().findFirst().map(this::withBindings);
    }

    @Override
    public List<Policy> listByRegion(
            UUID tenantId, UUID regionId, String status, long offset, int limit) {
        StringBuilder sql = new StringBuilder("SELECT " + COLUMNS + " FROM policy p"
                + " WHERE p.tenant_id = ?"
                + " AND EXISTS (SELECT 1 FROM policy_binding b"
                + " WHERE b.tenant_id = p.tenant_id AND b.policy_id = p.policy_id AND b.region_id = ?)");
        List<Object> args = new ArrayList<>();
        args.add(tenantId);
        args.add(regionId);
        if (status != null) {
            sql.append(" AND p.status = ?");
            args.add(status);
        }
        sql.append(" ORDER BY p.priority ASC, p.updated_at DESC, p.policy_id ASC LIMIT ? OFFSET ?");
        args.add(limit);
        args.add(offset);
        return jdbc.query(sql.toString(), mapper(), args.toArray()).stream()
                .map(this::withBindings)
                .toList();
    }

    @Override
    public long countByRegion(UUID tenantId, UUID regionId, String status) {
        StringBuilder sql = new StringBuilder("SELECT count(*) FROM policy p"
                + " WHERE p.tenant_id = ?"
                + " AND EXISTS (SELECT 1 FROM policy_binding b"
                + " WHERE b.tenant_id = p.tenant_id AND b.policy_id = p.policy_id AND b.region_id = ?)");
        List<Object> args = new ArrayList<>();
        args.add(tenantId);
        args.add(regionId);
        if (status != null) {
            sql.append(" AND p.status = ?");
            args.add(status);
        }
        Long count = jdbc.queryForObject(sql.toString(), Long.class, args.toArray());
        return count == null ? 0 : count;
    }

    @Override
    public List<Policy> listActiveByRegion(UUID tenantId, UUID regionId) {
        return jdbc.query(
                        "SELECT " + COLUMNS + " FROM policy p WHERE p.tenant_id = ?"
                                + " AND p.status = 'ACTIVE'"
                                + " AND EXISTS (SELECT 1 FROM policy_binding b"
                                + " WHERE b.tenant_id = p.tenant_id AND b.policy_id = p.policy_id"
                                + " AND b.region_id = ?)"
                                + " ORDER BY p.priority ASC, p.policy_id ASC",
                        mapper(),
                        tenantId,
                        regionId)
                .stream()
                .map(this::withBindings)
                .toList();
    }

    private Policy withBindings(Policy policy) {
        List<PolicyBinding> bindings = jdbc.query(
                "SELECT region_id, device_group, effective_from, effective_until"
                        + " FROM policy_binding WHERE tenant_id = ? AND policy_id = ?"
                        + " ORDER BY region_id, device_group",
                (ResultSet rs, int rowNum) -> new PolicyBinding(
                        rs.getObject("region_id", UUID.class),
                        rs.getString("device_group"),
                        instantOf(rs.getTimestamp("effective_from")),
                        instantOf(rs.getTimestamp("effective_until"))),
                policy.tenantId(),
                policy.policyId());
        return new Policy(
                policy.policyId(),
                policy.tenantId(),
                policy.name(),
                policy.description(),
                policy.priority(),
                policy.actionType(),
                policy.actionTarget(),
                policy.requireApproval(),
                policy.matchRuleIds(),
                policy.matchRiskLevels(),
                policy.status(),
                bindings,
                policy.createdBy(),
                policy.updatedBy(),
                policy.createdAt(),
                policy.updatedAt(),
                policy.version());
    }

    private static RowMapper<Policy> mapper() {
        return (ResultSet rs, int rowNum) -> new Policy(
                rs.getObject("policy_id", UUID.class),
                rs.getObject("tenant_id", UUID.class),
                rs.getString("name"),
                rs.getString("description"),
                rs.getInt("priority"),
                rs.getString("action_type"),
                rs.getString("action_target"),
                (Boolean) rs.getObject("require_approval"),
                readList(rs.getString("match_rule_ids")),
                readList(rs.getString("match_risk_levels")),
                rs.getString("status"),
                List.of(),
                rs.getString("created_by"),
                rs.getString("updated_by"),
                rs.getTimestamp("created_at").toInstant(),
                rs.getTimestamp("updated_at").toInstant(),
                rs.getInt("version"));
    }

    private String writeList(List<String> values) {
        return objectMapper.writeValueAsString(values == null ? List.of() : values);
    }

    private static List<String> readList(String raw) {
        if (raw == null || raw.isBlank()) {
            return List.of();
        }
        ObjectMapper mapper = new ObjectMapper();
        JsonNode node = mapper.readTree(raw);
        if (node == null || !node.isArray()) {
            return List.of();
        }
        List<String> values = new ArrayList<>();
        for (JsonNode item : node) {
            if (item.isTextual()) {
                values.add(item.asString());
            }
        }
        return List.copyOf(values);
    }

    private static Timestamp timestampOf(Instant instant) {
        return instant == null ? null : Timestamp.from(instant);
    }

    private static Instant instantOf(Timestamp timestamp) {
        return timestamp == null ? null : timestamp.toInstant();
    }
}
