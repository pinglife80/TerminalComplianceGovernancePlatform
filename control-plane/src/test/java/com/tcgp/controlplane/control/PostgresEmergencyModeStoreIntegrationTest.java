package com.tcgp.controlplane.control;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Clock;
import java.time.Instant;
import java.time.ZoneOffset;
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

/** V13 应急模式 PostgreSQL 仓储集成测试：只读/摘流持久化、版本递增、重启重载与租户/区域隔离。 */
@Testcontainers(disabledWithoutDocker = true)
class PostgresEmergencyModeStoreIntegrationTest {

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
    void persistsReadOnlyAndRegionShedAndIsolatesTenant_STD_SEC_01() {
        InMemoryAuditSink auditSink = new InMemoryAuditSink();
        Clock clock = Clock.fixed(Instant.parse("2026-12-24T16:00:00Z"), ZoneOffset.UTC);
        EmergencyModeService service =
                new EmergencyModeService(new PostgresEmergencyModeStore(jdbc), auditSink, clock);
        TenantContext contextA = new TenantContext(
                TENANT_A, REGION_A, "admin-a", Set.of(Role.ADMIN), "req-mode-1");
        TenantContext contextB = new TenantContext(
                TENANT_B, REGION_B, "admin-b", Set.of(Role.ADMIN), "req-mode-2");

        EmergencyModeStatus engaged = service.switchMode(
                contextA,
                EmergencyMode.MODE_READ_ONLY,
                new EmergencyModeRequest(
                        "REGION", REGION_A.toString(), true, "演练只读", "CHG-1", "reviewer-b"));
        assertThat(engaged.effective().active()).isTrue();
        assertThat(engaged.effective().region()).isTrue();
        assertThat(engaged.items()).singleElement()
                .satisfies(item -> assertThat(item.version()).isEqualTo(1));
        assertThat(service.readOnlyEffective(TENANT_A, REGION_A)).isTrue();
        assertThat(service.readOnlyEffective(TENANT_B, REGION_B)).isFalse();

        EmergencyModeService restarted =
                new EmergencyModeService(new PostgresEmergencyModeStore(jdbc), auditSink, clock);
        assertThat(restarted.status(contextA, EmergencyMode.MODE_READ_ONLY).effective().active())
                .isTrue();
        EmergencyModeStatus released = restarted.switchMode(
                contextA,
                EmergencyMode.MODE_READ_ONLY,
                new EmergencyModeRequest(
                        "REGION", REGION_A.toString(), false, "解除只读", "CHG-1", "reviewer-b"));
        assertThat(released.effective().active()).isFalse();
        assertThat(released.items()).singleElement()
                .satisfies(item -> assertThat(item.version()).isEqualTo(2));

        EmergencyModeStatus shed = restarted.switchMode(
                contextA,
                EmergencyMode.MODE_REGION_SHED,
                new EmergencyModeRequest(
                        "REGION", REGION_A.toString(), true, "区域摘流", "CHG-2", "reviewer-b"));
        assertThat(shed.effective().active()).isTrue();
        assertThat(restarted.regionShedEffective(TENANT_A, REGION_A)).isTrue();
        assertThat(restarted.regionShedEffective(TENANT_A, REGION_B)).isFalse();
        assertThat(restarted.regionShedEffective(TENANT_B, REGION_A)).isFalse();

        assertThat(auditSink.events())
                .extracting(event -> event.action())
                .contains("control.read_only.engage", "control.read_only.release", "control.region_shed.engage");
    }
}
