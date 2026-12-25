package com.tcgp.controlplane.policy;

import java.sql.ResultSet;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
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

/** 控制面 PostgreSQL 策略、版本快照与区域对账仓储（V8/V18 迁移）。 */
@Component
@ConditionalOnProperty(
        name = "tcgp.policy.store",
        havingValue = "postgres",
        matchIfMissing = true)
public class PostgresPolicyStore implements PolicyStore {

    private static final String COLUMNS = """
            policy_id, tenant_id, name, description, priority, action_type, action_target,
            require_approval, match_rule_ids, match_risk_levels, status, version,
            rollout_mode, canary_percent, created_by, updated_by, created_at, updated_at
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
            setTenantScope(policy.tenantId(), null);
            jdbc.update(
                    """
                    INSERT INTO policy (
                        policy_id, tenant_id, name, description, priority, action_type, action_target,
                        require_approval, match_rule_ids, match_risk_levels, status, version,
                        rollout_mode, canary_percent, created_by, updated_by, created_at, updated_at)
                    VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?::jsonb, ?, ?, ?, ?, ?, ?, ?, ?)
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
                        rollout_mode = EXCLUDED.rollout_mode,
                        canary_percent = EXCLUDED.canary_percent,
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
                    policy.rolloutMode(),
                    policy.canaryPercent(),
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
            jdbc.update(
                    """
                    INSERT INTO policy_version (
                        tenant_id, policy_id, version, name, description, priority, action_type,
                        action_target, require_approval, match_rule_ids, match_risk_levels,
                        status, rollout_mode, canary_percent, bindings, created_by, created_at)
                    VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?::jsonb, ?, ?, ?, ?::jsonb, ?, ?)
                    ON CONFLICT (tenant_id, policy_id, version) DO NOTHING
                    """,
                    policy.tenantId(),
                    policy.policyId(),
                    policy.version(),
                    policy.name(),
                    policy.description() == null ? "" : policy.description(),
                    policy.priority(),
                    policy.actionType(),
                    policy.actionTarget() == null ? "" : policy.actionTarget(),
                    policy.requireApproval(),
                    writeList(policy.matchRuleIds()),
                    writeList(policy.matchRiskLevels()),
                    policy.status(),
                    policy.rolloutMode(),
                    policy.canaryPercent(),
                    writeBindings(policy.bindings()),
                    policy.updatedBy(),
                    Timestamp.from(policy.updatedAt()));
            return policy;
        });
    }

    private void setTenantScope(UUID tenantId, UUID regionId) {
        jdbc.queryForObject("SELECT set_config('app.tenant_id', ?, true)", String.class, tenantId.toString());
        if (regionId != null) {
            jdbc.queryForObject("SELECT set_config('app.region_id', ?, true)", String.class, regionId.toString());
        }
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

    @Override
    public List<PolicyVersion> listVersions(UUID tenantId, UUID policyId) {
        return transactions.execute(status -> {
            setTenantScope(tenantId, null);
            return jdbc.query(
                    """
                    SELECT tenant_id, policy_id, version, name, description, priority, action_type,
                           action_target, require_approval, match_rule_ids, match_risk_levels,
                           status, rollout_mode, canary_percent, bindings, created_by, created_at
                    FROM policy_version
                    WHERE tenant_id = ? AND policy_id = ?
                    ORDER BY version DESC
                    """,
                    this::mapVersion,
                    tenantId,
                    policyId);
        });
    }

    @Override
    public PolicyVersion findVersion(UUID tenantId, UUID policyId, int version) {
        return transactions.execute(status -> {
            setTenantScope(tenantId, null);
            List<PolicyVersion> items = jdbc.query(
                    """
                    SELECT tenant_id, policy_id, version, name, description, priority, action_type,
                           action_target, require_approval, match_rule_ids, match_risk_levels,
                           status, rollout_mode, canary_percent, bindings, created_by, created_at
                    FROM policy_version
                    WHERE tenant_id = ? AND policy_id = ? AND version = ?
                    """,
                    this::mapVersion,
                    tenantId,
                    policyId,
                    version);
            return items.isEmpty() ? null : items.get(0);
        });
    }

    @Override
    public void saveRegionState(PolicyRegionState state) {
        transactions.executeWithoutResult(status -> {
            setTenantScope(state.tenantId(), state.regionId());
            jdbc.update(
                    """
                    INSERT INTO policy_region_state (
                        tenant_id, region_id, policy_id, device_group, version, reported_at)
                    VALUES (?, ?, ?, ?, ?, ?)
                    ON CONFLICT (tenant_id, region_id, policy_id, device_group) DO UPDATE SET
                        version = EXCLUDED.version,
                        reported_at = EXCLUDED.reported_at
                    """,
                    state.tenantId(),
                    state.regionId(),
                    state.policyId(),
                    state.deviceGroup(),
                    state.version(),
                    Timestamp.from(state.reportedAt()));
        });
    }

    @Override
    public List<PolicyRegionState> listRegionStates(UUID tenantId, UUID regionId) {
        return transactions.execute(status -> {
            setTenantScope(tenantId, regionId);
            return jdbc.query(
                    """
                    SELECT tenant_id, region_id, policy_id, device_group, version, reported_at
                    FROM policy_region_state
                    WHERE tenant_id = ? AND region_id = ?
                    ORDER BY policy_id, device_group
                    """,
                    (rs, rowNum) -> new PolicyRegionState(
                            rs.getObject("tenant_id", UUID.class),
                            rs.getObject("region_id", UUID.class),
                            rs.getObject("policy_id", UUID.class),
                            rs.getString("device_group"),
                            rs.getInt("version"),
                            rs.getTimestamp("reported_at").toInstant()),
                    tenantId,
                    regionId);
        });
    }

    @Override
    public Optional<PolicyRegionState> findRegionState(
            UUID tenantId, UUID regionId, UUID policyId, String deviceGroup) {
        List<PolicyRegionState> items = listRegionStates(tenantId, regionId).stream()
                .filter(state -> state.policyId().equals(policyId)
                        && state.deviceGroup().equals(deviceGroup))
                .toList();
        return items.stream().findFirst();
    }

    private PolicyVersion mapVersion(ResultSet rs, int rowNum) {
        try {
            return new PolicyVersion(
                    rs.getObject("policy_id", UUID.class),
                    rs.getObject("tenant_id", UUID.class),
                    rs.getInt("version"),
                    rs.getString("name"),
                    rs.getString("description"),
                    rs.getInt("priority"),
                    rs.getString("action_type"),
                    rs.getString("action_target"),
                    (Boolean) rs.getObject("require_approval"),
                    readList(rs.getString("match_rule_ids")),
                    readList(rs.getString("match_risk_levels")),
                    rs.getString("status"),
                    rs.getString("rollout_mode"),
                    (Integer) rs.getObject("canary_percent"),
                    readBindings(rs.getString("bindings")),
                    rs.getString("created_by"),
                    rs.getTimestamp("created_at").toInstant());
        } catch (Exception ex) {
            throw new IllegalStateException("映射策略版本失败", ex);
        }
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
                policy.version(),
                policy.rolloutMode(),
                policy.canaryPercent());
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
                rs.getInt("version"),
                rs.getString("rollout_mode"),
                (Integer) rs.getObject("canary_percent"));
    }

    private String writeList(List<String> values) {
        return objectMapper.writeValueAsString(values == null ? List.of() : values);
    }

    private String writeBindings(List<PolicyBinding> bindings) {
        List<Map<String, Object>> output = new ArrayList<>();
        for (PolicyBinding binding : bindings == null ? List.<PolicyBinding>of() : bindings) {
            Map<String, Object> item = new LinkedHashMap<>();
            item.put("regionId", binding.regionId().toString());
            item.put("deviceGroup", binding.deviceGroup());
            item.put("effectiveFrom", binding.effectiveFrom() == null ? null : binding.effectiveFrom().toString());
            item.put("effectiveUntil", binding.effectiveUntil() == null ? null : binding.effectiveUntil().toString());
            output.add(item);
        }
        return objectMapper.writeValueAsString(output);
    }

    private static List<PolicyBinding> readBindings(String raw) {
        if (raw == null || raw.isBlank()) {
            return List.of();
        }
        ObjectMapper mapper = new ObjectMapper();
        JsonNode node = mapper.readTree(raw);
        if (node == null || !node.isArray()) {
            return List.of();
        }
        List<PolicyBinding> bindings = new ArrayList<>();
        for (JsonNode item : node) {
            String regionId = item.path("regionId").isTextual() ? item.path("regionId").asString() : "";
            String deviceGroup = item.path("deviceGroup").isTextual() ? item.path("deviceGroup").asString() : "*";
            String from = item.path("effectiveFrom").isTextual() ? item.path("effectiveFrom").asString() : null;
            String until = item.path("effectiveUntil").isTextual() ? item.path("effectiveUntil").asString() : null;
            bindings.add(new PolicyBinding(
                    UUID.fromString(regionId),
                    deviceGroup,
                    from == null ? null : Instant.parse(from),
                    until == null ? null : Instant.parse(until)));
        }
        return List.copyOf(bindings);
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
