package com.tcgp.controlplane.audit;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.audit.AuditChainVerifier.VerificationReport;
import com.tcgp.controlplane.security.Role;
import java.time.Instant;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import javax.sql.DataSource;
import org.flywaydb.core.Flyway;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.postgresql.ds.PGSimpleDataSource;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.datasource.DataSourceTransactionManager;
import org.testcontainers.containers.PostgreSQLContainer;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;

/** STD-DATA-001 §9、STD-QA-001 §7：真实 PostgreSQL 审计完整性与恢复测试。 */
@Testcontainers(disabledWithoutDocker = true)
class PostgresAuditPersistenceIntegrationTest {

    private static final UUID TENANT = UUID.fromString("11111111-1111-1111-1111-111111111111");
    private static final UUID OTHER_TENANT = UUID.fromString("22222222-2222-2222-2222-222222222222");
    private static final UUID REGION = UUID.fromString("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa");

    @Container
    private static final PostgreSQLContainer<?> POSTGRES = new PostgreSQLContainer<>("postgres:16-alpine");

    private static DataSource dataSource;

    private JdbcTemplate jdbc;
    private PostgresAuditSink chainStore;
    private PostgresAuditRetryStore retryStore;
    private InMemoryAuditAlertSink alerts;

    @BeforeAll
    static void migrate() {
        PGSimpleDataSource postgres = new PGSimpleDataSource();
        postgres.setUrl(POSTGRES.getJdbcUrl());
        postgres.setUser(POSTGRES.getUsername());
        postgres.setPassword(POSTGRES.getPassword());
        dataSource = postgres;
        Flyway.configure().dataSource(dataSource).load().migrate();
    }

    @BeforeEach
    void setUp() {
        jdbc = new JdbcTemplate(dataSource);
        jdbc.update("TRUNCATE audit_pending_event, audit_record, audit_chain_anchor");
        DataSourceTransactionManager transactionManager = new DataSourceTransactionManager(dataSource);
        chainStore = new PostgresAuditSink(jdbc, transactionManager);
        retryStore = new PostgresAuditRetryStore(jdbc, transactionManager);
        alerts = new InMemoryAuditAlertSink();
    }

    @Test
    void recordsSequenceAndAnchorsRemainSeparatedByTenantAndScope() {
        chainStore.record(event(TENANT, REGION, "first"));
        chainStore.record(event(TENANT, REGION, "second"));
        chainStore.record(event(OTHER_TENANT, REGION, "other-tenant"));
        chainStore.record(event(TENANT, null, "center"));

        assertThat(chainStore.records(TENANT, REGION))
                .extracting(AuditRecord::seqNo)
                .containsExactly(1L, 2L);
        assertThat(chainStore.records(OTHER_TENANT, REGION))
                .extracting(AuditRecord::seqNo)
                .containsExactly(1L);
        assertThat(chainStore.records(TENANT, null))
                .extracting(AuditRecord::chainScope, AuditRecord::seqNo)
                .containsExactly(org.assertj.core.groups.Tuple.tuple("center", 1L));
        assertThat(verify(TENANT, REGION).valid()).isTrue();
    }

    @Test
    void contentTamperingIsDetected() {
        writeChain(2);
        jdbc.update("UPDATE audit_record SET reason = 'tampered' WHERE tenant_id = ? AND seq_no = 2", TENANT);

        assertThat(problems()).anyMatch(problem -> problem.contains("hash 不匹配"));
    }

    @Test
    void brokenPreviousHashIsDetected() {
        writeChain(2);
        jdbc.update(
                "UPDATE audit_record SET prev_hash = ? WHERE tenant_id = ? AND seq_no = 2",
                AuditHashChain.GENESIS_HASH,
                TENANT);

        assertThat(problems()).anyMatch(problem -> problem.contains("prev_hash 断裂"));
    }

    @Test
    void sequenceGapIsDetected() {
        writeChain(3);
        jdbc.update("DELETE FROM audit_record WHERE tenant_id = ? AND seq_no = 2", TENANT);

        assertThat(problems())
                .anyMatch(problem -> problem.contains("seq_no 不连续"))
                .anyMatch(problem -> problem.contains("链长度与独立锚点不符"));
    }

    @Test
    void tailDeletionIsDetectedByPersistedAnchor() {
        writeChain(3);
        jdbc.update("DELETE FROM audit_record WHERE tenant_id = ? AND seq_no = 3", TENANT);

        assertThat(problems())
                .anyMatch(problem -> problem.contains("链长度与独立锚点不符"))
                .anyMatch(problem -> problem.contains("链尾与独立锚点不符"));
    }

    @Test
    void wholeChainDeletionIsDetectedByPersistedAnchor() {
        writeChain(2);
        jdbc.update(
                "DELETE FROM audit_record WHERE tenant_id = ? AND chain_scope = ?",
                TENANT,
                "region:" + REGION);

        VerificationReport report = verify(TENANT, REGION);
        assertThat(report.valid()).isFalse();
        assertThat(report.chains()).singleElement().satisfies(chain -> {
            assertThat(chain.length()).isZero();
            assertThat(chain.problems()).anyMatch(problem -> problem.contains("整链删除"));
        });
    }

    @Test
    void pendingEventRecoversAfterRepositoryRestartWithoutAnotherBusinessWrite() {
        UUID eventId = UUID.randomUUID();
        AuditSink unavailable = (id, event) -> {
            throw new IllegalStateException("synthetic database outage");
        };
        ResilientAuditSink firstProcess = new ResilientAuditSink(unavailable, retryStore, alerts);

        AuditWriteResult queued = firstProcess.record(eventId, event(TENANT, REGION, "recover-me"));
        assertThat(queued.status()).isEqualTo(AuditWriteResult.Status.QUEUED);
        assertThat(firstProcess.pendingCount()).isEqualTo(1);

        DataSourceTransactionManager restartedTransactions = new DataSourceTransactionManager(dataSource);
        ResilientAuditSink restarted = new ResilientAuditSink(
                new PostgresAuditSink(jdbc, restartedTransactions),
                new PostgresAuditRetryStore(jdbc, restartedTransactions),
                alerts);
        restarted.retryPending();

        assertThat(restarted.pendingCount()).isZero();
        assertThat(chainStore.records(TENANT, REGION))
                .extracting(AuditRecord::action, AuditRecord::seqNo)
                .containsExactly(org.assertj.core.groups.Tuple.tuple("recover-me", 1L));
        assertThat(verify(TENANT, REGION).valid()).isTrue();
    }

    @Test
    void retryAfterCrashBetweenAppendAndQueueDeleteIsIdempotent() {
        UUID eventId = UUID.randomUUID();
        AuditEvent event = event(TENANT, REGION, "idempotent-retry");
        assertThat(retryStore.enqueue(eventId, event, Instant.now(), 10)).isTrue();
        chainStore.record(eventId, event);

        new ResilientAuditSink(chainStore, retryStore, alerts).retryPending();

        assertThat(chainStore.records(TENANT, REGION)).hasSize(1);
        assertThat(chainStore.anchors(TENANT, REGION).get(0).expectedLength()).isEqualTo(1);
        assertThat(retryStore.pendingCount()).isZero();
    }

    @Test
    void cursorAndMaximumPageQueriesUseBounded64BitOffsets() {
        chainStore.record(event(TENANT, REGION, "cursor-page"));
        chainStore.record(event(TENANT, REGION, "cursor-page"));
        chainStore.record(event(TENANT, REGION, "cursor-page"));

        AuditQueryResult firstPage = chainStore.query(cursorQuery(null));
        assertThat(firstPage.records()).singleElement()
                .satisfies(record -> assertThat(record.seqNo()).isEqualTo(3));
        assertThat(firstPage.nextCursor()).isNotBlank();
        assertThat(firstPage.limit()).isEqualTo(1);

        AuditQueryResult secondPage = chainStore.query(cursorQuery(firstPage.nextCursor()));
        assertThat(secondPage.records()).singleElement()
                .satisfies(record -> assertThat(record.seqNo()).isEqualTo(2));
        assertThat(secondPage.nextCursor()).isNotBlank();

        AuditQueryResult replayed = chainStore.query(cursorQuery(null));
        assertThat(replayed.records()).extracting(AuditRecord::seqNo).containsExactly(3L);
        assertThat(replayed.nextCursor()).isEqualTo(firstPage.nextCursor());

        AuditQueryResult largePage = chainStore.query(new AuditQuery(
                TENANT,
                REGION,
                null,
                null,
                null,
                "cursor-page",
                null,
                Integer.MAX_VALUE,
                200));
        assertThat(largePage.total()).isEqualTo(3);
        assertThat(largePage.page()).isEqualTo(Integer.MAX_VALUE);
        assertThat(largePage.records()).isEmpty();
        assertThat(largePage.nextCursor()).isNull();
    }

    private static AuditQuery cursorQuery(String cursor) {
        return new AuditQuery(
                TENANT, REGION, null, null, null, "cursor-page", null, 1, 20, cursor, 1);
    }

    private void writeChain(int size) {
        for (int index = 1; index <= size; index++) {
            chainStore.record(event(TENANT, REGION, "action-" + index));
        }
    }

    private List<String> problems() {
        VerificationReport report = verify(TENANT, REGION);
        assertThat(report.valid()).isFalse();
        return report.chains().get(0).problems();
    }

    private VerificationReport verify(UUID tenantId, UUID regionId) {
        return AuditChainVerifier.verify(
                chainStore.records(tenantId, regionId), chainStore.anchors(tenantId, regionId));
    }

    private static AuditEvent event(UUID tenantId, UUID regionId, String action) {
        return new AuditEvent(
                tenantId,
                regionId,
                "auditor",
                Set.of(Role.AUDITOR),
                action,
                "rule:R-AUDIT-TEST",
                "before",
                "after",
                "SUCCESS",
                "synthetic",
                "req-postgres",
                "test-agent",
                Instant.parse("2026-01-01T00:00:00Z"));
    }
}
