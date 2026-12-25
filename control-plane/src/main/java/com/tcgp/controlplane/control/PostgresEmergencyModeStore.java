package com.tcgp.controlplane.control;

import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Component;

/** 控制面 PostgreSQL 应急模式仓储（V13 迁移）。 */
@Component
@ConditionalOnProperty(
        name = "tcgp.emergency-mode.store",
        havingValue = "postgres",
        matchIfMissing = true)
public class PostgresEmergencyModeStore implements EmergencyModeStore {

    private static final String COLUMNS = """
            mode_id, tenant_id, mode, scope, region_id, enabled, reason,
            approval_id, approved_by, actor, created_at, updated_at, version
            """;

    private final JdbcTemplate jdbc;

    public PostgresEmergencyModeStore(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    @Override
    public Optional<EmergencyMode> findByScope(
            UUID tenantId, String mode, String scope, UUID regionId) {
        List<EmergencyMode> rows = jdbc.query(
                "SELECT " + COLUMNS + " FROM emergency_mode"
                        + " WHERE tenant_id = ? AND mode = ? AND scope = ? AND region_id = ?",
                this::mapRow,
                tenantId,
                mode,
                scope,
                regionId);
        return rows.stream().findFirst();
    }

    @Override
    public List<EmergencyMode> listForRegion(UUID tenantId, UUID regionId) {
        return jdbc.query(
                "SELECT " + COLUMNS + " FROM emergency_mode"
                        + " WHERE tenant_id = ? AND (scope = 'GLOBAL' OR region_id = ?)"
                        + " ORDER BY mode, scope, region_id",
                this::mapRow,
                tenantId,
                regionId);
    }

    @Override
    public EmergencyMode save(EmergencyMode mode) {
        jdbc.update(
                """
                INSERT INTO emergency_mode (
                    mode_id, tenant_id, mode, scope, region_id, enabled, reason,
                    approval_id, approved_by, actor, created_at, updated_at, version)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT (tenant_id, mode, scope, region_id) DO UPDATE SET
                    enabled = EXCLUDED.enabled,
                    reason = EXCLUDED.reason,
                    approval_id = EXCLUDED.approval_id,
                    approved_by = EXCLUDED.approved_by,
                    actor = EXCLUDED.actor,
                    updated_at = EXCLUDED.updated_at,
                    version = EXCLUDED.version
                """,
                mode.modeId(),
                mode.tenantId(),
                mode.mode(),
                mode.scope(),
                mode.regionId(),
                mode.enabled(),
                mode.reason(),
                mode.approvalId(),
                mode.approvedBy(),
                mode.actor(),
                Timestamp.from(mode.createdAt()),
                Timestamp.from(mode.updatedAt()),
                mode.version());
        return mode;
    }

    private EmergencyMode mapRow(ResultSet rs, int rowNum) throws SQLException {
        return new EmergencyMode(
                rs.getObject("mode_id", UUID.class),
                rs.getObject("tenant_id", UUID.class),
                rs.getString("mode"),
                rs.getString("scope"),
                rs.getObject("region_id", UUID.class),
                rs.getBoolean("enabled"),
                rs.getString("reason"),
                rs.getString("approval_id"),
                rs.getString("approved_by"),
                rs.getString("actor"),
                instantOf(rs.getTimestamp("created_at")),
                instantOf(rs.getTimestamp("updated_at")),
                rs.getInt("version"));
    }

    private static Instant instantOf(Timestamp timestamp) {
        return timestamp == null ? null : timestamp.toInstant();
    }
}
