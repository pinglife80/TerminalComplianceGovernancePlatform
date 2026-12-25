package com.tcgp.controlplane.model;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.model.ModelGovernanceModels.DriftRecord;
import com.tcgp.controlplane.model.ModelGovernanceModels.ModelRouting;
import com.tcgp.controlplane.model.ModelGovernanceModels.ModelVersion;
import java.time.Instant;
import java.util.List;
import java.util.UUID;
import javax.sql.DataSource;
import org.flywaydb.core.Flyway;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.Test;
import org.postgresql.ds.PGSimpleDataSource;
import org.springframework.dao.DataAccessException;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.datasource.DataSourceTransactionManager;
import org.springframework.transaction.support.TransactionTemplate;
import org.testcontainers.containers.PostgreSQLContainer;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;
import tools.jackson.databind.ObjectMapper;

/** V15 模型治理 PostgreSQL 仓储集成测试：迁移、RLS 隔离、元数据不可变与漂移追加。 */
@Testcontainers(disabledWithoutDocker = true)
class PostgresModelStoreIntegrationTest {

    private static final ObjectMapper MAPPER = new ObjectMapper();
    private static final UUID TENANT_A = UUID.randomUUID();
    private static final UUID TENANT_B = UUID.randomUUID();
    private static final UUID REGION_A = UUID.randomUUID();
    private static final UUID REGION_B = UUID.randomUUID();
    private static final Instant NOW = Instant.parse("2026-12-25T06:00:00Z");

    @Container
    private static final PostgreSQLContainer<?> POSTGRES = new PostgreSQLContainer<>("postgres:16-alpine");

    private static JdbcTemplate jdbc;
    private static PostgresModelStore store;
    private static TransactionTemplate transactions;

    @BeforeAll
    static void migrate() {
        PGSimpleDataSource dataSource = new PGSimpleDataSource();
        dataSource.setUrl(POSTGRES.getJdbcUrl());
        dataSource.setUser(POSTGRES.getUsername());
        dataSource.setPassword(POSTGRES.getPassword());
        Flyway.configure().dataSource(dataSource).locations("classpath:db/migration").load().migrate();
        jdbc = new JdbcTemplate((DataSource) dataSource);
        transactions = new TransactionTemplate(new DataSourceTransactionManager((DataSource) dataSource));
        store = new PostgresModelStore(jdbc, MAPPER);
    }

    @Test
    void persistsVersionsRoutingDriftAndEnforcesRlsAndImmutability() {
        UUID versionId = UUID.randomUUID();
        ModelVersion version = new ModelVersion(
                versionId,
                TENANT_A,
                REGION_A,
                "behavior-baseline",
                1,
                "laptop|employee|cn-east",
                "behavior-v1",
                MAPPER.valueToTree(java.util.Map.of("samples", 120)),
                MAPPER.valueToTree(java.util.Map.of("recall", 0.88)),
                "a".repeat(64),
                "hmac-sha256:" + "b".repeat(64),
                "ai-owner",
                "CANDIDATE",
                MAPPER.valueToTree(java.util.Map.of("defaultAction", "ALERT_ONLY")),
                "admin-a",
                NOW,
                NOW);

        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_A, REGION_A);
            store.lockModel(TENANT_A, REGION_A, "behavior-baseline");
            store.insertVersion(version);
        });

        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_A, REGION_A);
            ModelVersion loaded = store.findVersion(TENANT_A, REGION_A, "behavior-baseline", 1).orElseThrow();
            assertThat(loaded.checksum()).isEqualTo("a".repeat(64));
            assertThat(loaded.metrics().path("recall").asDouble()).isEqualTo(0.88);
            store.updateVersionStatus(TENANT_A, REGION_A, "behavior-baseline", 1, "PRODUCTION", NOW);
            ModelRouting routing = new ModelRouting(
                    TENANT_A,
                    REGION_A,
                    "behavior-baseline",
                    1,
                    null,
                    null,
                    List.of(),
                    null,
                    "admin-a",
                    NOW);
            store.saveRouting(routing);
            store.saveRouting(new ModelRouting(
                    TENANT_A,
                    REGION_A,
                    "behavior-baseline",
                    1,
                    null,
                    2,
                    List.of("laptop|employee|cn-east"),
                    20,
                    "admin-a",
                    NOW));
            ModelRouting storedRouting = store.findRouting(TENANT_A, REGION_A, "behavior-baseline").orElseThrow();
            assertThat(storedRouting.canaryVersion()).isEqualTo(2);
            assertThat(storedRouting.canaryPercent()).isEqualTo(20);
            assertThat(storedRouting.canaryDeviceGroups()).containsExactly("laptop|employee|cn-east");
            assertThatThrownBy(() -> jdbc.update(
                            "UPDATE model_version SET checksum = ? WHERE id = ?",
                            "c".repeat(64),
                            versionId))
                    .isInstanceOf(DataAccessException.class);
            assertThatThrownBy(() -> jdbc.update("DELETE FROM model_version WHERE id = ?", versionId))
                    .isInstanceOf(DataAccessException.class);
        });

        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_A, REGION_A);
            DriftRecord record = new DriftRecord(
                    UUID.randomUUID(),
                    TENANT_A,
                    REGION_A,
                    "behavior-baseline",
                    1,
                    0.3,
                    0.25,
                    0.25,
                    0.2,
                    "behavior-v1",
                    true,
                    "ALERT",
                    false,
                    1,
                    "admin-a",
                    NOW,
                    NOW);
            store.insertDrift(record);
            assertThat(store.listDrift(TENANT_A, REGION_A, "behavior-baseline")).hasSize(1);
            assertThatThrownBy(() -> jdbc.update("DELETE FROM model_drift_record WHERE id = ?", record.id()))
                    .isInstanceOf(DataAccessException.class);
        });

        // 跨租户/跨区域 RLS 隔离。
        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_B, REGION_B);
            assertThat(store.findVersion(TENANT_B, REGION_B, "behavior-baseline", 1)).isEmpty();
            assertThat(store.findRouting(TENANT_B, REGION_B, "behavior-baseline")).isEmpty();
            assertThat(store.listDrift(TENANT_B, REGION_B, null)).isEmpty();
        });
        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_A, REGION_B);
            assertThat(store.findVersion(TENANT_A, REGION_B, "behavior-baseline", 1)).isEmpty();
        });
    }
}
