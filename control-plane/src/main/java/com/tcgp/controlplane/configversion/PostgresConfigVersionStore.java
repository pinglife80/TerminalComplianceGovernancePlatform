package com.tcgp.controlplane.configversion;

import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Component;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

/** 控制面 PostgreSQL 配置版本仓储（V12 迁移）。 */
@Component
@ConditionalOnProperty(
        name = "tcgp.config-version.store",
        havingValue = "postgres",
        matchIfMissing = true)
public class PostgresConfigVersionStore implements ConfigVersionStore {

    private static final String COLUMNS = """
            id, tenant_id, region_id, type, scope, version, checksum, content_ref, content,
            rollout_mode, canary_percent, effective_from, effective_until, status, created_by,
            published_by, published_at, created_at, updated_at
            """;

    private final JdbcTemplate jdbc;
    private final ObjectMapper objectMapper;

    public PostgresConfigVersionStore(JdbcTemplate jdbc, ObjectMapper objectMapper) {
        this.jdbc = jdbc;
        this.objectMapper = objectMapper;
    }

    @Override
    public List<ConfigVersion> list(
            UUID tenantId,
            UUID regionId,
            String type,
            String scope,
            String status,
            int limit,
            int offset) {
        List<Object> args = new ArrayList<>();
        String where = whereClause(tenantId, regionId, type, scope, status, args);
        args.add(limit);
        args.add(offset);
        return jdbc.query(
                "SELECT " + COLUMNS + " FROM config_version" + where
                        + " ORDER BY type ASC, scope ASC, version DESC LIMIT ? OFFSET ?",
                this::map,
                args.toArray());
    }

    @Override
    public long count(
            UUID tenantId, UUID regionId, String type, String scope, String status) {
        List<Object> args = new ArrayList<>();
        String where = whereClause(tenantId, regionId, type, scope, status, args);
        Long total = jdbc.queryForObject(
                "SELECT count(*) FROM config_version" + where, Long.class, args.toArray());
        return total == null ? 0 : total;
    }

    @Override
    public Optional<ConfigVersion> find(UUID tenantId, UUID regionId, UUID configId) {
        return jdbc.query(
                        "SELECT " + COLUMNS
                                + " FROM config_version"
                                + " WHERE tenant_id = ? AND region_id = ? AND id = ?",
                        this::map,
                        tenantId,
                        regionId,
                        configId)
                .stream()
                .findFirst();
    }

    @Override
    public int maxVersion(UUID tenantId, String type, String scope) {
        Integer max = jdbc.queryForObject(
                "SELECT coalesce(max(version), 0) FROM config_version"
                        + " WHERE tenant_id = ? AND type = ? AND scope = ?",
                Integer.class,
                tenantId,
                type,
                scope);
        return max == null ? 0 : max;
    }

    @Override
    public ConfigVersion save(ConfigVersion config) {
        String content = objectMapper.writeValueAsString(config.content());
        try {
            jdbc.update(
                    """
                    INSERT INTO config_version (
                        id, tenant_id, region_id, type, scope, version, checksum, content_ref, content,
                        rollout_mode, canary_percent, effective_from, effective_until, status,
                        created_by, published_by, published_at, created_at, updated_at)
                    VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                    ON CONFLICT (id) DO UPDATE SET
                        status = EXCLUDED.status,
                        published_by = EXCLUDED.published_by,
                        published_at = EXCLUDED.published_at,
                        updated_at = EXCLUDED.updated_at
                    """,
                    config.configId(),
                    config.tenantId(),
                    config.regionId(),
                    config.type(),
                    config.scope(),
                    config.version(),
                    config.checksum(),
                    config.contentRef(),
                    content,
                    config.rolloutMode(),
                    config.canaryPercent(),
                    timestampOf(config.effectiveFrom()),
                    timestampOf(config.effectiveUntil()),
                    config.status(),
                    config.createdBy(),
                    config.publishedBy(),
                    timestampOf(config.publishedAt()),
                    timestampOf(config.createdAt()),
                    timestampOf(config.updatedAt()));
        } catch (DuplicateKeyException ex) {
            throw new ConfigVersionConflictException(
                    "配置版本已存在：" + config.type() + "/" + config.scope()
                            + "/v" + config.version());
        }
        return config;
    }

    @Override
    public List<ConfigVersion> latestPublished(UUID tenantId, UUID regionId) {
        return jdbc.query(
                "SELECT DISTINCT ON (type, scope) " + COLUMNS
                        + " FROM config_version"
                        + " WHERE tenant_id = ? AND region_id = ? AND status = 'PUBLISHED'"
                        + " ORDER BY type ASC, scope ASC, version DESC",
                this::map,
                tenantId,
                regionId);
    }

    @Override
    public void saveRegionState(ConfigRegionState state) {
        jdbc.update(
                """
                INSERT INTO config_region_state (
                    tenant_id, region_id, config_id, type, scope, version, checksum,
                    rollout_mode, canary_percent, rollout_summary, reported_at)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT (tenant_id, region_id, type, scope) DO UPDATE SET
                    config_id = EXCLUDED.config_id,
                    version = EXCLUDED.version,
                    checksum = EXCLUDED.checksum,
                    rollout_mode = EXCLUDED.rollout_mode,
                    canary_percent = EXCLUDED.canary_percent,
                    rollout_summary = EXCLUDED.rollout_summary,
                    reported_at = EXCLUDED.reported_at
                """,
                state.tenantId(),
                state.regionId(),
                state.configId(),
                state.type(),
                state.scope(),
                state.version(),
                state.checksum(),
                state.rolloutMode(),
                state.canaryPercent(),
                state.rolloutSummary(),
                timestampOf(state.reportedAt()));
    }

    @Override
    public List<ConfigRegionState> listRegionStates(UUID tenantId, UUID regionId) {
        return jdbc.query(
                """
                SELECT tenant_id, region_id, config_id, type, scope, version, checksum,
                       rollout_mode, canary_percent, rollout_summary, reported_at
                FROM config_region_state
                WHERE tenant_id = ? AND region_id = ?
                ORDER BY type ASC, scope ASC
                """,
                (rs, rowNum) -> new ConfigRegionState(
                        rs.getObject("tenant_id", UUID.class),
                        rs.getObject("region_id", UUID.class),
                        rs.getObject("config_id", UUID.class),
                        rs.getString("type"),
                        rs.getString("scope"),
                        rs.getInt("version"),
                        rs.getString("checksum"),
                        rs.getString("rollout_mode"),
                        (Integer) rs.getObject("canary_percent"),
                        rs.getString("rollout_summary"),
                        instantOf(rs.getTimestamp("reported_at"))),
                tenantId,
                regionId);
    }

    private static String whereClause(
            UUID tenantId,
            UUID regionId,
            String type,
            String scope,
            String status,
            List<Object> args) {
        StringBuilder where = new StringBuilder(" WHERE tenant_id = ? AND region_id = ?");
        args.add(tenantId);
        args.add(regionId);
        if (type != null) {
            where.append(" AND type = ?");
            args.add(type);
        }
        if (scope != null) {
            where.append(" AND scope = ?");
            args.add(scope);
        }
        if (status != null) {
            where.append(" AND status = ?");
            args.add(status);
        }
        return where.toString();
    }

    private ConfigVersion map(ResultSet rs, int rowNum) throws SQLException {
        String rawContent = rs.getString("content");
        JsonNode content = rawContent == null ? null : objectMapper.readTree(rawContent);
        return new ConfigVersion(
                rs.getObject("id", UUID.class),
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("type"),
                rs.getString("scope"),
                rs.getInt("version"),
                rs.getString("checksum"),
                rs.getString("content_ref"),
                content,
                rs.getString("rollout_mode"),
                (Integer) rs.getObject("canary_percent"),
                instantOf(rs.getTimestamp("effective_from")),
                instantOf(rs.getTimestamp("effective_until")),
                rs.getString("status"),
                rs.getString("created_by"),
                rs.getString("published_by"),
                instantOf(rs.getTimestamp("published_at")),
                instantOf(rs.getTimestamp("created_at")),
                instantOf(rs.getTimestamp("updated_at")));
    }

    private static Timestamp timestampOf(Instant instant) {
        return instant == null ? null : Timestamp.from(instant);
    }

    private static Instant instantOf(Timestamp timestamp) {
        return timestamp == null ? null : timestamp.toInstant();
    }
}
