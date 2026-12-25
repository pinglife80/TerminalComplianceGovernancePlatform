package com.tcgp.controlplane.model;

import com.tcgp.controlplane.model.ModelGovernanceExceptions.Conflict;
import com.tcgp.controlplane.model.ModelGovernanceModels.DriftRecord;
import com.tcgp.controlplane.model.ModelGovernanceModels.ModelRouting;
import com.tcgp.controlplane.model.ModelGovernanceModels.ModelVersion;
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

/** 控制面 PostgreSQL 模型治理仓储（V15 迁移）。 */
@Component
@ConditionalOnProperty(
        name = "tcgp.model.store",
        havingValue = "postgres",
        matchIfMissing = true)
public class PostgresModelStore implements ModelStore {

    private static final TypeReference<List<String>> STRING_LIST = new TypeReference<>() {};

    private final JdbcTemplate jdbc;
    private final ObjectMapper objectMapper;

    public PostgresModelStore(JdbcTemplate jdbc, ObjectMapper objectMapper) {
        this.jdbc = jdbc;
        this.objectMapper = objectMapper;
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
    public void lockModel(UUID tenantId, UUID regionId, String name) {
        jdbc.query(
                "SELECT pg_advisory_xact_lock(hashtext(?), hashtext(?))",
                resultSet -> {
                },
                tenantId + "|" + regionId,
                "MODEL:" + name);
    }

    @Override
    public List<ModelVersion> listVersions(UUID tenantId, UUID regionId, String name) {
        StringBuilder sql = new StringBuilder(
                """
                SELECT id, tenant_id, region_id, name, version, group_key, feature_version,
                       training_range, metrics, checksum, signature, owner, status, model_card,
                       created_by, created_at, updated_at
                FROM model_version WHERE tenant_id = ? AND region_id = ?
                """);
        java.util.List<Object> args = new java.util.ArrayList<>();
        args.add(tenantId);
        args.add(regionId);
        if (name != null) {
            sql.append(" AND name = ?");
            args.add(name);
        }
        sql.append(" ORDER BY name ASC, version ASC");
        return jdbc.query(sql.toString(), this::mapVersion, args.toArray());
    }

    @Override
    public Optional<ModelVersion> findVersion(
            UUID tenantId, UUID regionId, String name, int version) {
        return jdbc.query(
                        """
                        SELECT id, tenant_id, region_id, name, version, group_key, feature_version,
                               training_range, metrics, checksum, signature, owner, status, model_card,
                               created_by, created_at, updated_at
                        FROM model_version
                        WHERE tenant_id = ? AND region_id = ? AND name = ? AND version = ?
                        """,
                        this::mapVersion,
                        tenantId,
                        regionId,
                        name,
                        version)
                .stream()
                .findFirst();
    }

    @Override
    public void insertVersion(ModelVersion version) {
        try {
            jdbc.update(
                    """
                    INSERT INTO model_version
                        (id, tenant_id, region_id, name, version, group_key, feature_version,
                         training_range, metrics, checksum, signature, owner, status, model_card,
                         created_by, created_at, updated_at)
                    VALUES (?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?::jsonb, ?, ?, ?, ?, ?::jsonb, ?, ?, ?)
                    """,
                    version.id(),
                    version.tenantId(),
                    version.regionId(),
                    version.name(),
                    version.version(),
                    version.groupKey(),
                    version.featureVersion(),
                    json(version.trainingRange()),
                    json(version.metrics()),
                    version.checksum(),
                    version.signature(),
                    version.owner(),
                    version.status(),
                    json(version.modelCard()),
                    version.createdBy(),
                    timestampOf(version.createdAt()),
                    timestampOf(version.updatedAt()));
        } catch (DuplicateKeyException ex) {
            throw new Conflict("模型版本已存在且不可覆盖: " + version.name() + "@v" + version.version());
        }
    }

    @Override
    public void updateVersionStatus(
            UUID tenantId, UUID regionId, String name, int version, String status, Instant updatedAt) {
        int updated = jdbc.update(
                """
                UPDATE model_version SET status = ?, updated_at = ?
                WHERE tenant_id = ? AND region_id = ? AND name = ? AND version = ?
                """,
                status,
                timestampOf(updatedAt),
                tenantId,
                regionId,
                name,
                version);
        if (updated != 1) {
            throw new Conflict("模型版本不存在: " + name + "@v" + version);
        }
    }

    @Override
    public List<ModelRouting> listRoutings(UUID tenantId, UUID regionId) {
        return jdbc.query(
                """
                SELECT tenant_id, region_id, name, production_version, previous_production_version,
                       canary_version, canary_device_groups, canary_percent, updated_by, updated_at
                FROM model_routing WHERE tenant_id = ? AND region_id = ?
                ORDER BY name ASC
                """,
                this::mapRouting,
                tenantId,
                regionId);
    }

    @Override
    public Optional<ModelRouting> findRouting(UUID tenantId, UUID regionId, String name) {
        return jdbc.query(
                        """
                        SELECT tenant_id, region_id, name, production_version, previous_production_version,
                               canary_version, canary_device_groups, canary_percent, updated_by, updated_at
                        FROM model_routing WHERE tenant_id = ? AND region_id = ? AND name = ?
                        """,
                        this::mapRouting,
                        tenantId,
                        regionId,
                        name)
                .stream()
                .findFirst();
    }

    @Override
    public void saveRouting(ModelRouting routing) {
        jdbc.update(
                """
                INSERT INTO model_routing
                    (id, tenant_id, region_id, name, production_version, previous_production_version,
                     canary_version, canary_device_groups, canary_percent, updated_by, updated_at)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?, ?, ?)
                ON CONFLICT (tenant_id, region_id, name) DO UPDATE SET
                    production_version = EXCLUDED.production_version,
                    previous_production_version = EXCLUDED.previous_production_version,
                    canary_version = EXCLUDED.canary_version,
                    canary_device_groups = EXCLUDED.canary_device_groups,
                    canary_percent = EXCLUDED.canary_percent,
                    updated_by = EXCLUDED.updated_by,
                    updated_at = EXCLUDED.updated_at
                """,
                UUID.randomUUID(),
                routing.tenantId(),
                routing.regionId(),
                routing.name(),
                routing.productionVersion(),
                routing.previousProductionVersion(),
                routing.canaryVersion(),
                json(objectMapper.valueToTree(routing.canaryDeviceGroups() == null
                        ? List.of()
                        : routing.canaryDeviceGroups())),
                routing.canaryPercent(),
                routing.updatedBy(),
                timestampOf(routing.updatedAt()));
    }

    @Override
    public void insertDrift(DriftRecord record) {
        jdbc.update(
                """
                INSERT INTO model_drift_record
                    (id, tenant_id, region_id, name, version, psi, kl, threshold_psi, threshold_kl,
                     feature_version, breached, action, rolled_back, active_version, actor,
                     recorded_at, created_at)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                """,
                record.id(),
                record.tenantId(),
                record.regionId(),
                record.name(),
                record.version(),
                record.psi(),
                record.kl(),
                record.thresholdPsi(),
                record.thresholdKl(),
                record.featureVersion(),
                record.breached(),
                record.action(),
                record.rolledBack(),
                record.activeVersion(),
                record.actor(),
                timestampOf(record.recordedAt()),
                timestampOf(record.createdAt()));
    }

    @Override
    public List<DriftRecord> listDrift(UUID tenantId, UUID regionId, String name) {
        StringBuilder sql = new StringBuilder(
                """
                SELECT id, tenant_id, region_id, name, version, psi, kl, threshold_psi, threshold_kl,
                       feature_version, breached, action, rolled_back, active_version, actor,
                       recorded_at, created_at
                FROM model_drift_record WHERE tenant_id = ? AND region_id = ?
                """);
        java.util.List<Object> args = new java.util.ArrayList<>();
        args.add(tenantId);
        args.add(regionId);
        if (name != null) {
            sql.append(" AND name = ?");
            args.add(name);
        }
        sql.append(" ORDER BY recorded_at DESC, created_at DESC");
        return jdbc.query(sql.toString(), this::mapDrift, args.toArray());
    }

    private ModelVersion mapVersion(ResultSet rs, int rowNum) throws SQLException {
        return new ModelVersion(
                rs.getObject("id", UUID.class),
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("name"),
                rs.getInt("version"),
                rs.getString("group_key"),
                rs.getString("feature_version"),
                readTree(rs.getString("training_range")),
                readTree(rs.getString("metrics")),
                rs.getString("checksum"),
                rs.getString("signature"),
                rs.getString("owner"),
                rs.getString("status"),
                readTree(rs.getString("model_card")),
                rs.getString("created_by"),
                instantOf(rs.getTimestamp("created_at")),
                instantOf(rs.getTimestamp("updated_at")));
    }

    private ModelRouting mapRouting(ResultSet rs, int rowNum) throws SQLException {
        String rawGroups = rs.getString("canary_device_groups");
        List<String> groups = rawGroups == null
                ? List.of()
                : objectMapper.readValue(rawGroups, STRING_LIST);
        return new ModelRouting(
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("name"),
                (Integer) rs.getObject("production_version"),
                (Integer) rs.getObject("previous_production_version"),
                (Integer) rs.getObject("canary_version"),
                groups == null ? List.of() : groups,
                (Integer) rs.getObject("canary_percent"),
                rs.getString("updated_by"),
                instantOf(rs.getTimestamp("updated_at")));
    }

    private DriftRecord mapDrift(ResultSet rs, int rowNum) throws SQLException {
        Integer active = (Integer) rs.getObject("active_version");
        return new DriftRecord(
                rs.getObject("id", UUID.class),
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("name"),
                rs.getInt("version"),
                rs.getDouble("psi"),
                rs.getDouble("kl"),
                rs.getDouble("threshold_psi"),
                rs.getDouble("threshold_kl"),
                rs.getString("feature_version"),
                rs.getBoolean("breached"),
                rs.getString("action"),
                rs.getBoolean("rolled_back"),
                active,
                rs.getString("actor"),
                instantOf(rs.getTimestamp("recorded_at")),
                instantOf(rs.getTimestamp("created_at")));
    }

    private String json(JsonNode node) {
        return objectMapper.writeValueAsString(node == null ? objectMapper.getNodeFactory().nullNode() : node);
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
