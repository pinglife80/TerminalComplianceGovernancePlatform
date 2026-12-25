package com.tcgp.controlplane.configversion;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Clock;
import java.time.Instant;
import java.time.ZoneOffset;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import javax.sql.DataSource;
import org.flywaydb.core.Flyway;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.Test;
import org.postgresql.ds.PGSimpleDataSource;
import org.springframework.jdbc.core.JdbcTemplate;
import org.testcontainers.containers.PostgreSQLContainer;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;
import tools.jackson.databind.ObjectMapper;

/** V12 配置版本 PostgreSQL 仓储集成测试：版本单调递增、发布轨迹、重启重载与租户/区域隔离。 */
@Testcontainers(disabledWithoutDocker = true)
class PostgresConfigVersionStoreIntegrationTest {

    private static final ObjectMapper MAPPER = new ObjectMapper();
    private static final UUID TENANT_A = UUID.randomUUID();
    private static final UUID TENANT_B = UUID.randomUUID();
    private static final UUID REGION_A = UUID.randomUUID();
    private static final UUID REGION_B = UUID.randomUUID();

    @Container
    private static final PostgreSQLContainer<?> POSTGRES = new PostgreSQLContainer<>("postgres:16-alpine");

    private static JdbcTemplate jdbc;

    @BeforeAll
    static void migrate() {
        PGSimpleDataSource dataSource = new PGSimpleDataSource();
        dataSource.setUrl(POSTGRES.getJdbcUrl());
        dataSource.setUser(POSTGRES.getUsername());
        dataSource.setPassword(POSTGRES.getPassword());
        Flyway.configure()
                .dataSource(dataSource)
                .locations("classpath:db/migration")
                .load()
                .migrate();
        jdbc = new JdbcTemplate((DataSource) dataSource);
    }

    @Test
    void persistsMonotonicVersionsPublishTraceAndIsolatesTenantAndRegion() {
        InMemoryAuditSink auditSink = new InMemoryAuditSink();
        Clock clock = Clock.fixed(Instant.parse("2026-12-24T02:00:00Z"), ZoneOffset.UTC);
        ConfigVersionService service =
                new ConfigVersionService(new PostgresConfigVersionStore(jdbc, MAPPER), auditSink, MAPPER, clock);
        TenantContext contextA = new TenantContext(
                TENANT_A, REGION_A, "admin-a", Set.of(Role.ADMIN), "req-cfg-1");
        TenantContext contextB = new TenantContext(
                TENANT_B, REGION_B, "admin-b", Set.of(Role.ADMIN), "req-cfg-2");

        ConfigVersion v1 = service.create(
                contextA,
                new ConfigVersionCreateRequest(
                        "ingestion",
                        null,
                        MAPPER.valueToTree(Map.of("batchSize", 100, "format", "json")),
                        "FULL",
                        null,
                        null,
                        null));
        assertThat(v1.version()).isEqualTo(1);
        assertThat(v1.scope()).isEqualTo("region:" + REGION_A);
        assertThat(v1.status()).isEqualTo("DRAFT");
        ConfigVersion v2 = service.create(
                contextA,
                new ConfigVersionCreateRequest(
                        "INGESTION",
                        "region:" + REGION_A,
                        MAPPER.valueToTree(Map.of("batchSize", 200, "format", "json")),
                        "CANARY",
                        20,
                        null,
                        null));
        assertThat(v2.version()).isEqualTo(2);
        assertThat(v2.canaryPercent()).isEqualTo(20);

        // 另一区域/租户同类型+范围从 v1 开始，互不干扰。
        ConfigVersion otherRegion = service.create(
                contextB,
                new ConfigVersionCreateRequest(
                        "INGESTION",
                        null,
                        MAPPER.valueToTree(Map.of("batchSize", 50)),
                        "FULL",
                        null,
                        null,
                        null));
        assertThat(otherRegion.version()).isEqualTo(1);

        // 服务重启后重新构造仓储仍能读到草稿、最新发布为空。
        ConfigVersionService restarted = new ConfigVersionService(
                new PostgresConfigVersionStore(jdbc, MAPPER), auditSink, MAPPER, clock);
        ConfigVersionPage page = restarted.list(contextA, 1, 20, "ingestion", null, "DRAFT");
        assertThat(page.total()).isEqualTo(2);
        assertThat(page.items()).extracting(ConfigVersion::version).containsExactly(2, 1);
        assertThat(restarted.latestPublished(TENANT_A, REGION_A)).isEmpty();
        assertThat(restarted.list(contextB, 1, 20, null, null, null).total()).isEqualTo(1);
        assertThat(restarted.list(contextA, 1, 20, null, null, null).items())
                .noneMatch(item -> item.configId().equals(otherRegion.configId()));

        ConfigVersion published = restarted.publish(contextA, v2.configId());
        assertThat(published.status()).isEqualTo("PUBLISHED");
        assertThat(published.publishedBy()).isEqualTo("admin-a");
        assertThat(published.publishedAt()).isEqualTo(clock.instant());

        // 重复发布冲突；跨区域/跨租户发布视为不存在。
        assertThatThrownBy(() -> restarted.publish(contextA, v2.configId()))
                .isInstanceOf(ConfigVersionConflictException.class);
        assertThatThrownBy(() -> restarted.publish(contextB, v2.configId()))
                .isInstanceOf(ConfigVersionNotFoundException.class);
        assertThatThrownBy(() -> restarted.publish(
                        new TenantContext(TENANT_A, REGION_B, "admin-a", Set.of(Role.ADMIN), "r"),
                        v2.configId()))
                .isInstanceOf(ConfigVersionNotFoundException.class);

        // 最新已发布配置按类型+范围收敛，重启后保持；审计含发布前后快照。
        List<ConfigVersion> latest = new ConfigVersionService(
                        new PostgresConfigVersionStore(jdbc, MAPPER), auditSink, MAPPER, clock)
                .latestPublished(TENANT_A, REGION_A);
        assertThat(latest).singleElement().satisfies(item -> {
            assertThat(item.version()).isEqualTo(2);
            assertThat(item.checksum()).isEqualTo(v2.checksum());
            assertThat(item.rolloutMode()).isEqualTo("CANARY");
            assertThat(item.publishedBy()).isEqualTo("admin-a");
        });
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("config.publish");
            assertThat(event.beforeState()).contains("status=DRAFT").contains("version=2");
            assertThat(event.afterState()).contains("status=PUBLISHED");
        });

        // 发布 v1 后仍以版本号更大的 v2 作为期望状态。
        restarted.publish(contextA, v1.configId());
        assertThat(restarted.latestPublished(TENANT_A, REGION_A))
                .singleElement()
                .extracting(ConfigVersion::version)
                .isEqualTo(2);
    }
}
