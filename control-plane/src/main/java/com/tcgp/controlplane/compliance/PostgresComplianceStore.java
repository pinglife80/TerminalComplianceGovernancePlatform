package com.tcgp.controlplane.compliance;

import com.tcgp.controlplane.compliance.ComplianceExceptions.Conflict;
import com.tcgp.controlplane.compliance.ComplianceModels.Clause;
import com.tcgp.controlplane.compliance.ComplianceModels.Profile;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfileVersion;
import com.tcgp.controlplane.compliance.ComplianceModels.RenderedRule;
import com.tcgp.controlplane.compliance.ComplianceModels.RuleTemplate;
import com.tcgp.controlplane.compliance.ComplianceModels.Standard;
import com.tcgp.controlplane.compliance.ComplianceModels.TailoringItem;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Component;
import tools.jackson.core.type.TypeReference;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ObjectNode;

/** 控制面 PostgreSQL 合规标准库仓储（V14 迁移）。 */
@Component
@ConditionalOnProperty(
        name = "tcgp.compliance.store",
        havingValue = "postgres",
        matchIfMissing = true)
public class PostgresComplianceStore implements ComplianceStore {

    private static final TypeReference<List<TailoringItem>> TAILORING_LIST =
            new TypeReference<>() {};
    private static final TypeReference<List<RenderedRule>> RENDERED_RULE_LIST =
            new TypeReference<>() {};

    private final JdbcTemplate jdbc;
    private final ObjectMapper objectMapper;

    public PostgresComplianceStore(JdbcTemplate jdbc, ObjectMapper objectMapper) {
        this.jdbc = jdbc;
        this.objectMapper = objectMapper;
    }

    @Override
    public void seedCatalog(
            List<Standard> standards, List<Clause> clauses, List<RuleTemplate> templates) {
        for (Standard item : standards) {
            jdbc.update(
                    """
                    INSERT INTO compliance_standard
                        (code, name, version, publisher, description, created_at)
                    VALUES (?, ?, ?, ?, ?, ?)
                    ON CONFLICT (code) DO NOTHING
                    """,
                    item.code(),
                    item.name(),
                    item.version(),
                    item.publisher(),
                    item.description(),
                    timestampOf(item.createdAt()));
        }
        for (Clause item : clauses) {
            jdbc.update(
                    """
                    INSERT INTO compliance_clause
                        (standard_code, clause_id, title, control_domain, requirement,
                         baseline_level, sort_order, created_at)
                    VALUES (?, ?, ?, ?, ?, ?, ?, ?)
                    ON CONFLICT (standard_code, clause_id) DO NOTHING
                    """,
                    item.standardCode(),
                    item.clauseId(),
                    item.title(),
                    item.controlDomain(),
                    item.requirement(),
                    item.baselineLevel(),
                    item.sortOrder(),
                    timestampOf(item.createdAt()));
        }
        for (RuleTemplate item : templates) {
            jdbc.update(
                    """
                    INSERT INTO compliance_rule_template
                        (id, standard_code, clause_id, template_key, version, name, description,
                         rule_dsl, parameter_schema, default_params, risk_level, action_type,
                         created_by, created_at)
                    VALUES (?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?::jsonb, ?::jsonb, ?, ?, ?, ?)
                    ON CONFLICT (standard_code, template_key, version) DO NOTHING
                    """,
                    item.id(),
                    item.standardCode(),
                    item.clauseId(),
                    item.templateKey(),
                    item.version(),
                    item.name(),
                    item.description(),
                    json(item.ruleDsl()),
                    json(item.parameterSchema()),
                    json(item.defaultParams()),
                    item.riskLevel(),
                    item.actionType(),
                    item.createdBy(),
                    timestampOf(item.createdAt()));
        }
    }

    @Override
    public List<Standard> listStandards() {
        return jdbc.query(
                """
                SELECT code, name, version, publisher, description, created_at
                FROM compliance_standard ORDER BY code
                """,
                PostgresComplianceStore::mapStandard);
    }

    @Override
    public Optional<Standard> findStandard(String code) {
        return jdbc.query(
                        """
                        SELECT code, name, version, publisher, description, created_at
                        FROM compliance_standard WHERE code = ?
                        """,
                        PostgresComplianceStore::mapStandard,
                        code)
                .stream()
                .findFirst();
    }

    @Override
    public List<Clause> listClauses(String standardCode) {
        return jdbc.query(
                """
                SELECT standard_code, clause_id, title, control_domain, requirement,
                       baseline_level, sort_order, created_at
                FROM compliance_clause WHERE standard_code = ?
                ORDER BY sort_order ASC, clause_id ASC
                """,
                PostgresComplianceStore::mapClause,
                standardCode);
    }

    @Override
    public Optional<Clause> findClause(String standardCode, String clauseId) {
        return jdbc.query(
                        """
                        SELECT standard_code, clause_id, title, control_domain, requirement,
                               baseline_level, sort_order, created_at
                        FROM compliance_clause WHERE standard_code = ? AND clause_id = ?
                        """,
                        PostgresComplianceStore::mapClause,
                        standardCode,
                        clauseId)
                .stream()
                .findFirst();
    }

    @Override
    public List<RuleTemplate> listLatestTemplates(String standardCode, String clauseId) {
        StringBuilder sql = new StringBuilder(
                """
                SELECT DISTINCT ON (standard_code, template_key)
                       id, standard_code, clause_id, template_key, version, name, description,
                       rule_dsl, parameter_schema, default_params, risk_level, action_type,
                       created_by, created_at
                FROM compliance_rule_template WHERE 1 = 1
                """);
        java.util.List<Object> args = new java.util.ArrayList<>();
        if (standardCode != null) {
            sql.append(" AND standard_code = ?");
            args.add(standardCode);
        }
        if (clauseId != null) {
            sql.append(" AND clause_id = ?");
            args.add(clauseId);
        }
        sql.append("""
                 ORDER BY standard_code, template_key, version DESC
                """);
        List<RuleTemplate> rows = jdbc.query(sql.toString(), this::mapTemplate, args.toArray());
        return rows.stream()
                .sorted(java.util.Comparator.comparing(RuleTemplate::standardCode)
                        .thenComparing(RuleTemplate::clauseId)
                        .thenComparing(RuleTemplate::templateKey))
                .toList();
    }

    @Override
    public List<RuleTemplate> listTemplateVersions(String standardCode, String templateKey) {
        return jdbc.query(
                """
                SELECT id, standard_code, clause_id, template_key, version, name, description,
                       rule_dsl, parameter_schema, default_params, risk_level, action_type,
                       created_by, created_at
                FROM compliance_rule_template
                WHERE standard_code = ? AND template_key = ?
                ORDER BY version ASC
                """,
                this::mapTemplate,
                standardCode,
                templateKey);
    }

    @Override
    public Optional<RuleTemplate> findLatestTemplate(String standardCode, String templateKey) {
        return jdbc.query(
                        """
                        SELECT id, standard_code, clause_id, template_key, version, name, description,
                               rule_dsl, parameter_schema, default_params, risk_level, action_type,
                               created_by, created_at
                        FROM compliance_rule_template
                        WHERE standard_code = ? AND template_key = ?
                        ORDER BY version DESC LIMIT 1
                        """,
                        this::mapTemplate,
                        standardCode,
                        templateKey)
                .stream()
                .findFirst();
    }

    @Override
    public Optional<RuleTemplate> findTemplate(
            String standardCode, String templateKey, int version) {
        return jdbc.query(
                        """
                        SELECT id, standard_code, clause_id, template_key, version, name, description,
                               rule_dsl, parameter_schema, default_params, risk_level, action_type,
                               created_by, created_at
                        FROM compliance_rule_template
                        WHERE standard_code = ? AND template_key = ? AND version = ?
                        """,
                        this::mapTemplate,
                        standardCode,
                        templateKey,
                        version)
                .stream()
                .findFirst();
    }

    @Override
    public void lockTemplate(String standardCode, String templateKey) {
        advisoryLock("compliance-template", standardCode + "|" + templateKey);
    }

    @Override
    public RuleTemplate insertTemplate(RuleTemplate template) {
        try {
            jdbc.update(
                    """
                    INSERT INTO compliance_rule_template
                        (id, standard_code, clause_id, template_key, version, name, description,
                         rule_dsl, parameter_schema, default_params, risk_level, action_type,
                         created_by, created_at)
                    VALUES (?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?::jsonb, ?::jsonb, ?, ?, ?, ?)
                    """,
                    template.id(),
                    template.standardCode(),
                    template.clauseId(),
                    template.templateKey(),
                    template.version(),
                    template.name(),
                    template.description(),
                    json(template.ruleDsl()),
                    json(template.parameterSchema()),
                    json(template.defaultParams()),
                    template.riskLevel(),
                    template.actionType(),
                    template.createdBy(),
                    timestampOf(template.createdAt()));
        } catch (DuplicateKeyException ex) {
            throw new Conflict("合规模板版本已存在: " + template.standardCode()
                    + "/" + template.templateKey() + "@v" + template.version());
        }
        return template;
    }

    @Override
    public void scope(UUID tenantId, UUID regionId) {
        jdbc.queryForObject(
                """
                SELECT set_config('app.tenant_id', ?, true)
                    || set_config('app.region_id', ?, true)
                """,
                String.class,
                tenantId.toString(),
                regionId.toString());
    }

    @Override
    public void lockProfile(UUID tenantId, UUID regionId, String key) {
        advisoryLock(tenantId + "|" + regionId, key);
    }

    @Override
    public Optional<Profile> findProfile(UUID tenantId, UUID regionId, UUID profileId) {
        return jdbc.query(
                        """
                        SELECT id, tenant_id, region_id, standard_code, name, description,
                               latest_version, created_by, created_at, updated_at
                        FROM compliance_profile
                        WHERE tenant_id = ? AND region_id = ? AND id = ?
                        """,
                        this::mapProfile,
                        tenantId,
                        regionId,
                        profileId)
                .stream()
                .findFirst();
    }

    @Override
    public Optional<Profile> findProfileByName(
            UUID tenantId, UUID regionId, String standardCode, String name) {
        return jdbc.query(
                        """
                        SELECT id, tenant_id, region_id, standard_code, name, description,
                               latest_version, created_by, created_at, updated_at
                        FROM compliance_profile
                        WHERE tenant_id = ? AND region_id = ? AND standard_code = ? AND name = ?
                        """,
                        this::mapProfile,
                        tenantId,
                        regionId,
                        standardCode,
                        name)
                .stream()
                .findFirst();
    }

    @Override
    public List<Profile> listProfiles(UUID tenantId, UUID regionId, String standardCode) {
        StringBuilder sql = new StringBuilder(
                """
                SELECT id, tenant_id, region_id, standard_code, name, description,
                       latest_version, created_by, created_at, updated_at
                FROM compliance_profile WHERE tenant_id = ? AND region_id = ?
                """);
        java.util.List<Object> args = new java.util.ArrayList<>();
        args.add(tenantId);
        args.add(regionId);
        if (standardCode != null) {
            sql.append(" AND standard_code = ?");
            args.add(standardCode);
        }
        sql.append(" ORDER BY updated_at DESC, id ASC");
        return jdbc.query(sql.toString(), this::mapProfile, args.toArray());
    }

    @Override
    public void insertProfile(Profile profile) {
        try {
            jdbc.update(
                    """
                    INSERT INTO compliance_profile
                        (id, tenant_id, region_id, standard_code, name, description,
                         latest_version, created_by, created_at, updated_at)
                    VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                    """,
                    profile.id(),
                    profile.tenantId(),
                    profile.regionId(),
                    profile.standardCode(),
                    profile.name(),
                    profile.description(),
                    profile.latestVersion(),
                    profile.createdBy(),
                    timestampOf(profile.createdAt()),
                    timestampOf(profile.updatedAt()));
        } catch (DuplicateKeyException ex) {
            throw new Conflict("合规 Profile 名称已存在: " + profile.name());
        }
    }

    @Override
    public void updateProfile(Profile profile) {
        int updated = jdbc.update(
                """
                UPDATE compliance_profile
                SET name = ?, description = ?, latest_version = ?, updated_at = ?
                WHERE tenant_id = ? AND region_id = ? AND id = ?
                """,
                profile.name(),
                profile.description(),
                profile.latestVersion(),
                timestampOf(profile.updatedAt()),
                profile.tenantId(),
                profile.regionId(),
                profile.id());
        if (updated != 1) {
            throw new Conflict("合规 Profile 不存在或已变更: " + profile.id());
        }
    }

    @Override
    public Optional<ProfileVersion> findVersion(
            UUID tenantId, UUID regionId, UUID profileId, int version) {
        return jdbc.query(
                        """
                        SELECT id, tenant_id, region_id, profile_id, version, standard_code,
                               name, description, status, tailoring, rendered_rules,
                               created_by, published_by, published_at, created_at, updated_at
                        FROM compliance_profile_version
                        WHERE tenant_id = ? AND region_id = ? AND profile_id = ? AND version = ?
                        """,
                        this::mapVersion,
                        tenantId,
                        regionId,
                        profileId,
                        version)
                .stream()
                .findFirst();
    }

    @Override
    public Optional<ProfileVersion> latestVersion(
            UUID tenantId, UUID regionId, UUID profileId) {
        return jdbc.query(
                        """
                        SELECT id, tenant_id, region_id, profile_id, version, standard_code,
                               name, description, status, tailoring, rendered_rules,
                               created_by, published_by, published_at, created_at, updated_at
                        FROM compliance_profile_version
                        WHERE tenant_id = ? AND region_id = ? AND profile_id = ?
                        ORDER BY version DESC LIMIT 1
                        """,
                        this::mapVersion,
                        tenantId,
                        regionId,
                        profileId)
                .stream()
                .findFirst();
    }

    @Override
    public List<ProfileVersion> listVersions(
            UUID tenantId, UUID regionId, UUID profileId) {
        return jdbc.query(
                """
                SELECT id, tenant_id, region_id, profile_id, version, standard_code,
                       name, description, status, tailoring, rendered_rules,
                       created_by, published_by, published_at, created_at, updated_at
                FROM compliance_profile_version
                WHERE tenant_id = ? AND region_id = ? AND profile_id = ?
                ORDER BY version ASC
                """,
                this::mapVersion,
                tenantId,
                regionId,
                profileId);
    }

    @Override
    public void insertVersion(ProfileVersion version) {
        ObjectNode tailoring = objectMapper.createObjectNode();
        tailoring.set("items", objectMapper.valueToTree(version.tailoring()));
        try {
            jdbc.update(
                    """
                    INSERT INTO compliance_profile_version
                        (id, tenant_id, region_id, profile_id, version, standard_code, name,
                         description, status, tailoring, rendered_rules, created_by,
                         published_by, published_at, created_at, updated_at)
                    VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?::jsonb, ?, ?, ?, ?, ?)
                    """,
                    version.id(),
                    version.tenantId(),
                    version.regionId(),
                    version.profileId(),
                    version.version(),
                    version.standardCode(),
                    version.name(),
                    version.description(),
                    version.status(),
                    json(tailoring),
                    json(objectMapper.valueToTree(version.renderedRules())),
                    version.createdBy(),
                    version.publishedBy(),
                    timestampOf(version.publishedAt()),
                    timestampOf(version.createdAt()),
                    timestampOf(version.updatedAt()));
        } catch (DuplicateKeyException ex) {
            throw new Conflict("合规 Profile 版本已存在: v" + version.version());
        }
    }

    @Override
    public void updateVersion(ProfileVersion version) {
        int updated = jdbc.update(
                """
                UPDATE compliance_profile_version
                SET status = ?, rendered_rules = ?::jsonb, published_by = ?, published_at = ?,
                    updated_at = ?
                WHERE tenant_id = ? AND region_id = ? AND profile_id = ? AND version = ?
                """,
                version.status(),
                json(objectMapper.valueToTree(version.renderedRules())),
                version.publishedBy(),
                timestampOf(version.publishedAt()),
                timestampOf(version.updatedAt()),
                version.tenantId(),
                version.regionId(),
                version.profileId(),
                version.version());
        if (updated != 1) {
            throw new Conflict("合规 Profile 版本不存在: v" + version.version());
        }
    }

    private void advisoryLock(String scope, String key) {
        jdbc.query(
                "SELECT pg_advisory_xact_lock(hashtext(?), hashtext(?))",
                resultSet -> {
                },
                scope,
                key);
    }

    private String json(JsonNode node) {
        return objectMapper.writeValueAsString(node == null ? objectMapper.getNodeFactory().nullNode() : node);
    }

    private static Standard mapStandard(ResultSet rs, int rowNum) throws SQLException {
        return new Standard(
                rs.getString("code"),
                rs.getString("name"),
                rs.getString("version"),
                rs.getString("publisher"),
                rs.getString("description"),
                instantOf(rs.getTimestamp("created_at")));
    }

    private static Clause mapClause(ResultSet rs, int rowNum) throws SQLException {
        return new Clause(
                rs.getString("standard_code"),
                rs.getString("clause_id"),
                rs.getString("title"),
                rs.getString("control_domain"),
                rs.getString("requirement"),
                rs.getString("baseline_level"),
                rs.getInt("sort_order"),
                instantOf(rs.getTimestamp("created_at")));
    }

    private RuleTemplate mapTemplate(ResultSet rs, int rowNum) throws SQLException {
        return new RuleTemplate(
                rs.getObject("id", UUID.class),
                rs.getString("standard_code"),
                rs.getString("clause_id"),
                rs.getString("template_key"),
                rs.getInt("version"),
                rs.getString("name"),
                rs.getString("description"),
                readTree(rs.getString("rule_dsl")),
                readTree(rs.getString("parameter_schema")),
                readTree(rs.getString("default_params")),
                rs.getString("risk_level"),
                rs.getString("action_type"),
                rs.getString("created_by"),
                instantOf(rs.getTimestamp("created_at")));
    }

    private Profile mapProfile(ResultSet rs, int rowNum) throws SQLException {
        return new Profile(
                rs.getObject("id", UUID.class),
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("standard_code"),
                rs.getString("name"),
                rs.getString("description"),
                rs.getInt("latest_version"),
                rs.getString("created_by"),
                instantOf(rs.getTimestamp("created_at")),
                instantOf(rs.getTimestamp("updated_at")));
    }

    private ProfileVersion mapVersion(ResultSet rs, int rowNum) throws SQLException {
        JsonNode tailoringRoot = readTree(rs.getString("tailoring"));
        List<TailoringItem> tailoring = tailoringRoot != null && tailoringRoot.has("items")
                ? objectMapper.readValue(tailoringRoot.get("items").toString(), TAILORING_LIST)
                : List.of();
        List<RenderedRule> renderedRules = objectMapper.readValue(
                rs.getString("rendered_rules"), RENDERED_RULE_LIST);
        return new ProfileVersion(
                rs.getObject("id", UUID.class),
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getObject("profile_id", UUID.class),
                rs.getInt("version"),
                rs.getString("standard_code"),
                rs.getString("name"),
                rs.getString("description"),
                rs.getString("status"),
                tailoring,
                renderedRules == null ? List.of() : renderedRules,
                rs.getString("created_by"),
                rs.getString("published_by"),
                instantOf(rs.getTimestamp("published_at")),
                instantOf(rs.getTimestamp("created_at")),
                instantOf(rs.getTimestamp("updated_at")));
    }

    private JsonNode readTree(String raw) {
        return raw == null ? objectMapper.getNodeFactory().nullNode() : objectMapper.readTree(raw);
    }

    private static Timestamp timestampOf(Instant instant) {
        return instant == null ? null : Timestamp.from(instant);
    }

    private static Instant instantOf(Timestamp timestamp) {
        return timestamp == null ? null : timestamp.toInstant();
    }
}
