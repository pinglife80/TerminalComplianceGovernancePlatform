package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;

import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.UUID;
import javax.sql.DataSource;
import org.flywaydb.core.Flyway;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.Test;
import org.postgresql.ds.PGSimpleDataSource;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.datasource.DataSourceTransactionManager;
import org.springframework.transaction.PlatformTransactionManager;
import org.testcontainers.containers.PostgreSQLContainer;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;

/** V24 幂等结果 PostgreSQL 仓储集成测试：迁移、跨实例重放与 RLS 租户隔离（G2-25 / STD-DB-001）。 */
@Testcontainers(disabledWithoutDocker = true)
class PostgresIdempotencyStoreIntegrationTest {

    private static final UUID TENANT_A = UUID.randomUUID();
    private static final UUID TENANT_B = UUID.randomUUID();
    private static final UUID REGION_A = UUID.randomUUID();
    private static final UUID REGION_B = UUID.randomUUID();
    private static final Instant NOW = Instant.parse("2026-12-26T12:00:00Z");

    @Container
    private static final PostgreSQLContainer<?> POSTGRES =
            new PostgreSQLContainer<>("postgres:16-alpine");

    private static DataSource dataSource;

    @BeforeAll
    static void migrate() {
        PGSimpleDataSource pg = new PGSimpleDataSource();
        pg.setUrl(POSTGRES.getJdbcUrl());
        pg.setUser(POSTGRES.getUsername());
        pg.setPassword(POSTGRES.getPassword());
        dataSource = pg;
        Flyway.configure()
                .dataSource(dataSource)
                .locations("classpath:db/migration")
                .load()
                .migrate();
    }

    @Test
    void persistsReplaysAndIsolatesByTenantAndRegion() {
        PostgresIdempotencyStore store = newStore();
        IdempotencyStore.Key key = new IdempotencyStore.Key(
                TENANT_A.toString(),
                REGION_A.toString(),
                "operator-1",
                "POST",
                "/api/v1/rules",
                "idem-1");
        byte[] body = "{\"id\":\"r-1\"}".getBytes(StandardCharsets.UTF_8);
        store.save(key, new IdempotencyStore.StoredResponse(
                "fingerprint-a", 201, "application/json", body, NOW.plusSeconds(3600)));

        // 模拟另一副本/重启后查询持久化结果。
        PostgresIdempotencyStore restarted = newStore();
        IdempotencyStore.StoredResponse loaded = restarted.find(key).orElseThrow();
        assertThat(loaded.fingerprint()).isEqualTo("fingerprint-a");
        assertThat(loaded.status()).isEqualTo(201);
        assertThat(loaded.body()).isEqualTo(body);

        // 跨租户/跨区域不可见（RLS）。
        assertThat(store.find(new IdempotencyStore.Key(
                        TENANT_B.toString(),
                        REGION_A.toString(),
                        "operator-1",
                        "POST",
                        "/api/v1/rules",
                        "idem-1")))
                .isEmpty();
        assertThat(store.find(new IdempotencyStore.Key(
                        TENANT_A.toString(),
                        REGION_B.toString(),
                        "operator-1",
                        "POST",
                        "/api/v1/rules",
                        "idem-1")))
                .isEmpty();

        store.delete(key);
        assertThat(store.find(key)).isEmpty();
    }

    @Test
    void claimMutuallyExcludesAcrossInstancesAndReclaimsExpiredLease() {
        // ADR-0016 第 10 项 / Issue #393：跨副本幂等首次执行 claim 互斥与过期租约回收。
        PostgresIdempotencyStore first = newStore();
        PostgresIdempotencyStore second = newStore();
        IdempotencyStore.Key key = new IdempotencyStore.Key(
                TENANT_A.toString(),
                REGION_A.toString(),
                "operator-2",
                "POST",
                "/api/v1/rules",
                "idem-claim-1");
        Instant now = Instant.parse("2026-12-26T12:00:00Z");

        assertThat(first.claim(key, "fp-a", now, now.plusSeconds(30)))
                .isEqualTo(IdempotencyStore.ClaimOutcome.ACQUIRED);
        assertThat(second.claim(key, "fp-a", now, now.plusSeconds(30)))
                .isEqualTo(IdempotencyStore.ClaimOutcome.BUSY);
        assertThat(second.claim(key, "fp-b", now, now.plusSeconds(30)))
                .isEqualTo(IdempotencyStore.ClaimOutcome.CONFLICT);

        // 租约过期后可被其他副本回收并更新指纹。
        assertThat(second.claim(key, "fp-b", now.plusSeconds(31), now.plusSeconds(60)))
                .isEqualTo(IdempotencyStore.ClaimOutcome.ACQUIRED);
        // 旧副本按旧指纹释放不得误删新租约。
        first.release(key, "fp-a");
        assertThat(second.claim(key, "fp-b", now.plusSeconds(32), now.plusSeconds(60)))
                .isEqualTo(IdempotencyStore.ClaimOutcome.BUSY);
        second.release(key, "fp-b");
        assertThat(first.claim(key, "fp-b", now.plusSeconds(33), now.plusSeconds(60)))
                .isEqualTo(IdempotencyStore.ClaimOutcome.ACQUIRED);
        first.release(key, "fp-b");
        assertThat(second.claim(key, "fp-b", now.plusSeconds(34), now.plusSeconds(60)))
                .isEqualTo(IdempotencyStore.ClaimOutcome.ACQUIRED);
        second.release(key, "fp-b");
    }

    private static PostgresIdempotencyStore newStore() {
        JdbcTemplate jdbc = new JdbcTemplate(dataSource);
        PlatformTransactionManager manager = new DataSourceTransactionManager(dataSource);
        ObjectProvider<PlatformTransactionManager> provider = new ObjectProvider<>() {
            @Override
            public PlatformTransactionManager getObject(Object... args) {
                return manager;
            }

            @Override
            public PlatformTransactionManager getObject() {
                return manager;
            }

            @Override
            public PlatformTransactionManager getIfAvailable() {
                return manager;
            }
        };
        return new PostgresIdempotencyStore(jdbc, provider);
    }
}
