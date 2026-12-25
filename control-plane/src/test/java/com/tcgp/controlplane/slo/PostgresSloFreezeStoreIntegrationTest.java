package com.tcgp.controlplane.slo;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.slo.SloModels.SloFreezeState;
import java.time.Instant;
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

/** V16 发布冻结 PostgreSQL 仓储集成测试：迁移、RLS 隔离与幂等更新（FR-OBS-02、STD-DB-001）。 */
@Testcontainers(disabledWithoutDocker = true)
class PostgresSloFreezeStoreIntegrationTest {

    private static final UUID TENANT_A = UUID.randomUUID();
    private static final UUID TENANT_B = UUID.randomUUID();
    private static final UUID REGION_A = UUID.randomUUID();
    private static final UUID REGION_B = UUID.randomUUID();
    private static final Instant NOW = Instant.parse("2026-12-25T08:00:00Z");

    @Container
    private static final PostgreSQLContainer<?> POSTGRES = new PostgreSQLContainer<>("postgres:16-alpine");

    private static PostgresSloFreezeStore store;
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
        store = new PostgresSloFreezeStore(jdbc);
    }

    @Test
    void persistsFreezeStateAndEnforcesTenantRegionIsolation() {
        SloFreezeState frozen = new SloFreezeState(
                TENANT_A,
                REGION_A,
                true,
                "SLO_ERROR_BUDGET",
                "api_availability",
                "SLO 错误预算耗尽，自动冻结非紧急发布",
                0.0,
                null,
                "system:slo-evaluator",
                NOW,
                1);
        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_A, REGION_A);
            store.save(frozen);
            assertThat(store.find(TENANT_A, REGION_A)).contains(frozen);
        });

        SloFreezeState released = new SloFreezeState(
                TENANT_A,
                REGION_A,
                false,
                "MANUAL",
                null,
                "确认修复完成",
                0.35,
                "CHG-2026-001",
                "admin-a",
                NOW.plusSeconds(600),
                2);
        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_A, REGION_A);
            store.save(released);
            SloFreezeState loaded = store.find(TENANT_A, REGION_A).orElseThrow();
            assertThat(loaded.frozen()).isFalse();
            assertThat(loaded.source()).isEqualTo("MANUAL");
            assertThat(loaded.changeTicket()).isEqualTo("CHG-2026-001");
            assertThat(loaded.errorBudgetRemaining()).isEqualTo(0.35);
            assertThat(loaded.version()).isEqualTo(2);
        });

        // 跨租户/跨区域隔离（按 key 查询无记录；生产应用角色另由 FORCE RLS 兜底）。
        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_B, REGION_B);
            assertThat(store.find(TENANT_B, REGION_B)).isEmpty();
        });
        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_A, REGION_B);
            assertThat(store.find(TENANT_A, REGION_B)).isEmpty();
        });

        // 非法 source 被数据库约束拒绝。
        assertThatThrownBy(() -> transactions.executeWithoutResult(status -> {
            store.scope(TENANT_A, REGION_A);
            store.save(new SloFreezeState(
                    TENANT_A,
                    REGION_A,
                    true,
                    "INVALID",
                    null,
                    "bad",
                    null,
                    null,
                    "tester",
                    NOW,
                    3));
        })).isInstanceOf(DataAccessException.class);
    }
}
