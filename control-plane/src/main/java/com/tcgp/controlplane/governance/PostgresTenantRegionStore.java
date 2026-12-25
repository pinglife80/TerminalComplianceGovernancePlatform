package com.tcgp.controlplane.governance;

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

/** 控制面 PostgreSQL 租户与区域治理仓储（V11 迁移）。 */
@Component
@ConditionalOnProperty(
        name = "tcgp.governance.store",
        havingValue = "postgres",
        matchIfMissing = true)
public class PostgresTenantRegionStore implements TenantRegionStore {

    private static final String TENANT_COLUMNS = """
            tenant_id, name, status, created_by, updated_by, created_at, updated_at, revision
            """;
    private static final String REGION_COLUMNS = """
            tenant_id, region_id, name, timezone, data_retention_days, cross_border_policy,
            status, created_by, updated_by, created_at, updated_at, revision
            """;

    private final JdbcTemplate jdbc;

    public PostgresTenantRegionStore(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    @Override
    public Optional<Tenant> findTenant(UUID tenantId) {
        return jdbc.query(
                        "SELECT " + TENANT_COLUMNS + " FROM tenant WHERE tenant_id = ?",
                        this::mapTenant,
                        tenantId)
                .stream()
                .findFirst();
    }

    @Override
    public Tenant saveTenant(Tenant tenant) {
        jdbc.update(
                """
                INSERT INTO tenant (
                    tenant_id, name, status, created_by, updated_by, created_at, updated_at, revision)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT (tenant_id) DO UPDATE SET
                    name = EXCLUDED.name,
                    status = EXCLUDED.status,
                    updated_by = EXCLUDED.updated_by,
                    updated_at = EXCLUDED.updated_at,
                    revision = EXCLUDED.revision
                """,
                tenant.tenantId(),
                tenant.name(),
                tenant.status(),
                tenant.createdBy(),
                tenant.updatedBy(),
                Timestamp.from(tenant.createdAt()),
                Timestamp.from(tenant.updatedAt()),
                tenant.version());
        return tenant;
    }

    @Override
    public Optional<Region> findRegion(UUID tenantId, UUID regionId) {
        return jdbc.query(
                        "SELECT " + REGION_COLUMNS
                                + " FROM region WHERE tenant_id = ? AND region_id = ?",
                        this::mapRegion,
                        tenantId,
                        regionId)
                .stream()
                .findFirst();
    }

    @Override
    public List<Region> listRegions(UUID tenantId) {
        return jdbc.query(
                "SELECT " + REGION_COLUMNS
                        + " FROM region WHERE tenant_id = ? ORDER BY name ASC, region_id ASC",
                this::mapRegion,
                tenantId);
    }

    @Override
    public Region saveRegion(Region region) {
        jdbc.update(
                """
                INSERT INTO region (
                    tenant_id, region_id, name, timezone, data_retention_days, cross_border_policy,
                    status, created_by, updated_by, created_at, updated_at, revision)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT (tenant_id, region_id) DO UPDATE SET
                    name = EXCLUDED.name,
                    timezone = EXCLUDED.timezone,
                    data_retention_days = EXCLUDED.data_retention_days,
                    cross_border_policy = EXCLUDED.cross_border_policy,
                    status = EXCLUDED.status,
                    updated_by = EXCLUDED.updated_by,
                    updated_at = EXCLUDED.updated_at,
                    revision = EXCLUDED.revision
                """,
                region.tenantId(),
                region.regionId(),
                region.name(),
                region.timezone(),
                region.dataRetentionDays(),
                region.crossBorderPolicy(),
                region.status(),
                region.createdBy(),
                region.updatedBy(),
                Timestamp.from(region.createdAt()),
                Timestamp.from(region.updatedAt()),
                region.version());
        return region;
    }

    private Tenant mapTenant(ResultSet rs, int rowNum) throws SQLException {
        return new Tenant(
                rs.getObject("tenant_id", UUID.class),
                rs.getString("name"),
                rs.getString("status"),
                rs.getString("created_by"),
                rs.getString("updated_by"),
                instantOf(rs.getTimestamp("created_at")),
                instantOf(rs.getTimestamp("updated_at")),
                rs.getInt("revision"));
    }

    private Region mapRegion(ResultSet rs, int rowNum) throws SQLException {
        return new Region(
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("name"),
                rs.getString("timezone"),
                rs.getInt("data_retention_days"),
                rs.getString("cross_border_policy"),
                rs.getString("status"),
                rs.getString("created_by"),
                rs.getString("updated_by"),
                instantOf(rs.getTimestamp("created_at")),
                instantOf(rs.getTimestamp("updated_at")),
                rs.getInt("revision"));
    }

    private static Instant instantOf(Timestamp timestamp) {
        return timestamp == null ? null : timestamp.toInstant();
    }
}
