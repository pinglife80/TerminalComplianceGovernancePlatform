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

/** 控制面 PostgreSQL 急停开关仓储（V9 迁移）。 */
@Component
@ConditionalOnProperty(
        name = "tcgp.emergency-stop.store",
        havingValue = "postgres",
        matchIfMissing = true)
public class PostgresEmergencyStopStore implements EmergencyStopStore {

    private static final String COLUMNS = """
            stop_id, tenant_id, scope, region_id, device_group, enabled, reason,
            approval_id, approved_by, actor, created_at, updated_at, version
            """;

    private final JdbcTemplate jdbc;

    public PostgresEmergencyStopStore(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    @Override
    public Optional<EmergencyStop> findByScope(
            UUID tenantId, String scope, UUID regionId, String deviceGroup) {
        List<EmergencyStop> rows = jdbc.query(
                "SELECT " + COLUMNS + " FROM emergency_stop"
                        + " WHERE tenant_id = ? AND scope = ? AND region_id = ? AND device_group = ?",
                this::mapRow,
                tenantId,
                scope,
                regionId,
                deviceGroup);
        return rows.stream().findFirst();
    }

    @Override
    public List<EmergencyStop> listForRegion(UUID tenantId, UUID regionId) {
        return jdbc.query(
                "SELECT " + COLUMNS + " FROM emergency_stop"
                        + " WHERE tenant_id = ? AND (scope = 'GLOBAL' OR region_id = ?)"
                        + " ORDER BY scope, region_id, device_group",
                this::mapRow,
                tenantId,
                regionId);
    }

    @Override
    public EmergencyStop save(EmergencyStop stop) {
        jdbc.update(
                """
                INSERT INTO emergency_stop (
                    stop_id, tenant_id, scope, region_id, device_group, enabled, reason,
                    approval_id, approved_by, actor, created_at, updated_at, version)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT (tenant_id, scope, region_id, device_group) DO UPDATE SET
                    enabled = EXCLUDED.enabled,
                    reason = EXCLUDED.reason,
                    approval_id = EXCLUDED.approval_id,
                    approved_by = EXCLUDED.approved_by,
                    actor = EXCLUDED.actor,
                    updated_at = EXCLUDED.updated_at,
                    version = EXCLUDED.version
                """,
                stop.stopId(),
                stop.tenantId(),
                stop.scope(),
                stop.regionId(),
                stop.deviceGroup(),
                stop.enabled(),
                stop.reason(),
                stop.approvalId(),
                stop.approvedBy(),
                stop.actor(),
                Timestamp.from(stop.createdAt()),
                Timestamp.from(stop.updatedAt()),
                stop.version());
        return stop;
    }

    private EmergencyStop mapRow(ResultSet rs, int rowNum) throws SQLException {
        return new EmergencyStop(
                rs.getObject("stop_id", UUID.class),
                rs.getObject("tenant_id", UUID.class),
                rs.getString("scope"),
                rs.getObject("region_id", UUID.class),
                rs.getString("device_group"),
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
