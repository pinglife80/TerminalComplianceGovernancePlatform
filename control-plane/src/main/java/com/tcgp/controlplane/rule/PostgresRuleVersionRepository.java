package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.rule.RuleVersionStore.PublishedRule;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.context.annotation.Profile;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Repository;
import tools.jackson.databind.ObjectMapper;

@Repository
@Profile("!in-memory & !demo")
public class PostgresRuleVersionRepository implements RuleVersionRepository {

    private final JdbcClient jdbc;
    private final ObjectMapper objectMapper;

    public PostgresRuleVersionRepository(JdbcClient jdbc, ObjectMapper objectMapper) {
        this.jdbc = jdbc;
        this.objectMapper = objectMapper;
    }

    @Override
    public void scope(UUID tenantId) {
        jdbc.sql("SELECT set_config('app.tenant_id', :tenantId, true)")
                .param("tenantId", tenantId.toString())
                .query(String.class)
                .single();
    }

    @Override
    public void lockRule(UUID tenantId, String ruleId) {
        jdbc.sql("SELECT pg_advisory_xact_lock(hashtext(:tenantId), hashtext(:ruleId))")
                .param("tenantId", tenantId.toString())
                .param("ruleId", ruleId)
                .query(String.class)
                .single();
    }

    @Override
    public int latestVersion(UUID tenantId, String ruleId) {
        return jdbc.sql("""
                        SELECT COALESCE(MAX(version), 0)
                        FROM rule_version
                        WHERE tenant_id = :tenantId AND rule_id = :ruleId
                        """)
                .param("tenantId", tenantId)
                .param("ruleId", ruleId)
                .query(Integer.class)
                .single();
    }

    @Override
    public void insert(UUID tenantId, PublishedRule rule, String createdBy, Instant createdAt) {
        jdbc.sql("""
                        INSERT INTO rule_version (
                            tenant_id, rule_id, version, dsl_json, checksum,
                            created_by, created_at, updated_at)
                        VALUES (
                            :tenantId, :ruleId, :version, CAST(:dslJson AS jsonb), :checksum,
                            :createdBy, :createdAt, :createdAt)
                        """)
                .param("tenantId", tenantId)
                .param("ruleId", rule.ruleId())
                .param("version", rule.version())
                .param("dslJson", objectMapper.writeValueAsString(rule.dsl()))
                .param("checksum", rule.checksum())
                .param("createdBy", createdBy)
                .param("createdAt", Timestamp.from(createdAt))
                .update();
    }

    @Override
    public List<PublishedRule> history(UUID tenantId, String ruleId) {
        return jdbc.sql("""
                        SELECT rule_id, version, checksum, dsl_json::text AS dsl_json
                        FROM rule_version
                        WHERE tenant_id = :tenantId AND rule_id = :ruleId
                        ORDER BY version
                        """)
                .param("tenantId", tenantId)
                .param("ruleId", ruleId)
                .query(this::mapRule)
                .list();
    }

    @Override
    public Optional<PublishedRule> at(UUID tenantId, String ruleId, int version) {
        return jdbc.sql("""
                        SELECT rule_id, version, checksum, dsl_json::text AS dsl_json
                        FROM rule_version
                        WHERE tenant_id = :tenantId AND rule_id = :ruleId AND version = :version
                        """)
                .param("tenantId", tenantId)
                .param("ruleId", ruleId)
                .param("version", version)
                .query(this::mapRule)
                .optional();
    }

    @Override
    public Optional<PublishedRule> latest(UUID tenantId, String ruleId) {
        return jdbc.sql("""
                        SELECT rule_id, version, checksum, dsl_json::text AS dsl_json
                        FROM rule_version
                        WHERE tenant_id = :tenantId AND rule_id = :ruleId
                        ORDER BY version DESC
                        LIMIT 1
                        """)
                .param("tenantId", tenantId)
                .param("ruleId", ruleId)
                .query(this::mapRule)
                .optional();
    }

    private PublishedRule mapRule(ResultSet rs, int rowNum) throws SQLException {
        return new PublishedRule(
                rs.getString("rule_id"),
                rs.getInt("version"),
                rs.getString("checksum"),
                objectMapper.readTree(rs.getString("dsl_json")));
    }
}
