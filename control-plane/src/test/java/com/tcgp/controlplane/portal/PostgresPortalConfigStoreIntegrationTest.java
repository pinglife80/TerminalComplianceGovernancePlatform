package com.tcgp.controlplane.portal;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.portal.PortalModels.PortalConfig;
import java.time.Instant;
import java.util.Map;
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

/** V17 门户配置 PostgreSQL 仓储集成测试：迁移、RLS 隔离、JSON 文案往返与颜色约束（FR-POR-02、STD-DB-001）。 */
@Testcontainers(disabledWithoutDocker = true)
class PostgresPortalConfigStoreIntegrationTest {

    private static final ObjectMapper MAPPER = new ObjectMapper();
    private static final UUID TENANT_A = UUID.randomUUID();
    private static final UUID TENANT_B = UUID.randomUUID();
    private static final UUID REGION_A = UUID.randomUUID();
    private static final UUID REGION_B = UUID.randomUUID();
    private static final Instant NOW = Instant.parse("2026-12-25T12:00:00Z");

    @Container
    private static final PostgreSQLContainer<?> POSTGRES = new PostgreSQLContainer<>("postgres:16-alpine");

    private static PostgresPortalConfigStore store;
    private static TransactionTemplate transactions;

    @BeforeAll
    static void migrate() {
        PGSimpleDataSource dataSource = new PGSimpleDataSource();
        dataSource.setUrl(POSTGRES.getJdbcUrl());
        dataSource.setUser(POSTGRES.getUsername());
        dataSource.setPassword(POSTGRES.getPassword());
        Flyway.configure().dataSource(dataSource).locations("classpath:db/migration").load().migrate();
        JdbcTemplate jdbc = new JdbcTemplate((DataSource) dataSource);
        transactions = new TransactionTemplate(
                new DataSourceTransactionManager((DataSource) dataSource));
        store = new PostgresPortalConfigStore(jdbc, MAPPER);
    }

    @Test
    void persistsPortalConfigCopyJsonAndEnforcesScopeAndConstraints() {
        PortalConfig config = new PortalConfig(
                TENANT_A,
                REGION_A,
                "Acme 安全运营",
                "ACME",
                "#0f766e",
                "#112233",
                "#223344",
                "en-US",
                "UTC",
                Map.of(
                        "zh-CN", Map.of("app.title", "Acme 合规门户"),
                        "en-US", Map.of("login.title", "Acme Compliance Portal")),
                1,
                "admin-a",
                NOW);
        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_A, REGION_A);
            store.save(config);
            PortalConfig loaded = store.find(TENANT_A, REGION_A).orElseThrow();
            assertThat(loaded.brandName()).isEqualTo("Acme 安全运营");
            assertThat(loaded.themePrimaryColor()).isEqualTo("#0f766e");
            assertThat(loaded.copy().get("en-US").get("login.title"))
                    .isEqualTo("Acme Compliance Portal");
            assertThat(loaded.version()).isEqualTo(1);
        });

        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_B, REGION_B);
            assertThat(store.find(TENANT_B, REGION_B)).isEmpty();
        });
        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_A, REGION_B);
            assertThat(store.find(TENANT_A, REGION_B)).isEmpty();
        });

        // 数据库约束拒绝非法主题色。
        assertThatThrownBy(() -> transactions.executeWithoutResult(status -> {
            store.scope(TENANT_A, REGION_A);
            store.save(new PortalConfig(
                    TENANT_A,
                    REGION_A,
                    "Bad",
                    "BAD",
                    "red",
                    "#112233",
                    "#223344",
                    "zh-CN",
                    "UTC",
                    Map.of(),
                    2,
                    "admin-a",
                    NOW));
        })).isInstanceOf(DataAccessException.class);
    }
}
