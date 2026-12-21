package com.tcgp.controlplane.audit;

import static org.assertj.core.api.Assertions.assertThat;
import static org.awaitility.Awaitility.await;

import com.tcgp.controlplane.ControlPlaneApplication;
import com.tcgp.controlplane.security.Role;
import java.time.Duration;
import java.time.Instant;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.boot.WebApplicationType;
import org.springframework.boot.builder.SpringApplicationBuilder;
import org.springframework.context.ConfigurableApplicationContext;
import org.testcontainers.containers.PostgreSQLContainer;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;

/** Spec Task 3.2/3.3：真实应用上下文滚动重启及无后续写入自主补写。 */
@Testcontainers(disabledWithoutDocker = true)
class PostgresAuditRollingRestartIntegrationTest {

    private static final UUID TENANT = UUID.fromString("11111111-1111-1111-1111-111111111111");
    private static final UUID REGION = UUID.fromString("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa");

    @Container
    private static final PostgreSQLContainer<?> POSTGRES = new PostgreSQLContainer<>("postgres:16-alpine");

    @Test
    void rollingRestartPreservesChainAndSchedulerRecoversPendingEvent() {
        UUID pendingId = UUID.randomUUID();
        ConfigurableApplicationContext first = startContext(3_600_000);
        try {
            AuditWriteResult persisted = first.getBean(AuditSink.class)
                    .record(event("before-restart", "2026-01-01T00:00:00Z"));
            assertThat(persisted.persisted()).isTrue();
            assertThat(first.getBean(AuditRetryStore.class).enqueue(
                            pendingId,
                            event("recover-without-new-write", "2026-01-01T00:01:00Z"),
                            Instant.now(),
                            10))
                    .isTrue();
            assertThat(first.getBean(AuditQueryPort.class).records(TENANT, REGION)).hasSize(1);
        } finally {
            first.close();
        }

        ConfigurableApplicationContext second = startContext(50);
        try {
            await().atMost(Duration.ofSeconds(20)).untilAsserted(() -> {
                List<AuditRecord> records = second.getBean(AuditQueryPort.class).records(TENANT, REGION);
                assertThat(records)
                        .extracting(AuditRecord::action)
                        .containsExactly("before-restart", "recover-without-new-write");
            });

            AuditQueryPort query = second.getBean(AuditQueryPort.class);
            List<AuditRecord> records = query.records(TENANT, REGION);
            assertThat(records).extracting(AuditRecord::seqNo).containsExactly(1L, 2L);
            assertThat(records.get(1).id()).isEqualTo(pendingId);
            assertThat(second.getBean(ResilientAuditSink.class).pendingCount()).isZero();
            assertThat(query.anchors(TENANT, REGION).get(0).expectedLength()).isEqualTo(2);
            assertThat(AuditChainVerifier.verify(records, query.anchors(TENANT, REGION)).valid()).isTrue();
        } finally {
            second.close();
        }
    }

    private static ConfigurableApplicationContext startContext(long retryInitialDelayMs) {
        return new SpringApplicationBuilder(ControlPlaneApplication.class)
                .web(WebApplicationType.NONE)
                .properties(
                        "spring.main.banner-mode=off",
                        "spring.datasource.url=" + POSTGRES.getJdbcUrl(),
                        "spring.datasource.username=" + POSTGRES.getUsername(),
                        "spring.datasource.password=" + POSTGRES.getPassword(),
                        "spring.datasource.driver-class-name=org.postgresql.Driver",
                        "spring.datasource.hikari.maximum-pool-size=4",
                        "spring.flyway.enabled=true",
                        "tcgp.audit.store=postgres",
                        "tcgp.audit.retry.initial-delay-ms=" + retryInitialDelayMs,
                        "tcgp.audit.retry.interval-ms=50",
                        "tcgp.audit.verification-initial-delay-ms=3600000")
                .run("--spring.profiles.active=postgres-restart");
    }

    private static AuditEvent event(String action, String at) {
        return new AuditEvent(
                TENANT,
                REGION,
                "auditor",
                Set.of(Role.AUDITOR),
                action,
                "rule:R-ROLLING-RESTART",
                null,
                null,
                "SUCCESS",
                "synthetic",
                "req-restart",
                "test-agent",
                Instant.parse(at));
    }
}
