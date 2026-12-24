package com.tcgp.controlplane.audit;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.audit.AuditChainVerifier.VerificationReport;
import com.tcgp.controlplane.bff.DataPlaneClient.ReportMetrics;
import com.tcgp.controlplane.report.PostgresReportSubscriptionStore;
import com.tcgp.controlplane.report.RegionReportSnapshot;
import com.tcgp.controlplane.report.ReportSubscription;
import com.tcgp.controlplane.report.ReportSubscriptionRun;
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
import tools.jackson.databind.ObjectMapper;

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
    private PostgresRegionAuditAnchorStore regionAnchorStore;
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
        jdbc.update("TRUNCATE audit_pending_event, audit_record, audit_chain_anchor, region_audit_anchor,"
                + " report_subscription_run, report_subscription, report_snapshot");
        DataSourceTransactionManager transactionManager = new DataSourceTransactionManager(dataSource);
        chainStore = new PostgresAuditSink(jdbc, transactionManager);
        retryStore = new PostgresAuditRetryStore(jdbc, transactionManager);
        regionAnchorStore = new PostgresRegionAuditAnchorStore(jdbc);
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
    void regionAuditAnchorsRoundTripAndUpdateSameDate() {
        String hash1 = String.format("%064x", 1);
        String hash2 = String.format("%064x", 2);
        String scope = "region:" + REGION;
        RegionAuditAnchorReport first = new RegionAuditAnchorReport(
                TENANT, REGION, scope, "2026-12-23", 2, hash1, "anchors/1.json", hash2,
                null, null, Instant.parse("2026-12-23T00:00:00Z"));
        regionAnchorStore.save(first);

        List<RegionAuditAnchorReport> saved = regionAnchorStore.list(TENANT, scope);
        assertThat(saved).singleElement().satisfies(anchor -> {
            assertThat(anchor.tenantId()).isEqualTo(TENANT);
            assertThat(anchor.regionId()).isEqualTo(REGION);
            assertThat(anchor.anchorDate()).isEqualTo("2026-12-23");
            assertThat(anchor.chainLength()).isEqualTo(2);
            assertThat(anchor.rootHash()).isEqualTo(hash1);
            assertThat(anchor.previousAnchorDate()).isNull();
            assertThat(anchor.previousRootHash()).isNull();
        });

        RegionAuditAnchorReport next = new RegionAuditAnchorReport(
                TENANT, REGION, scope, "2026-12-24", 3, hash2, "anchors/2.json", hash1,
                "2026-12-23", hash1, Instant.parse("2026-12-24T00:00:00Z"));
        regionAnchorStore.save(next);
        assertThat(regionAnchorStore.list(TENANT, scope)).hasSize(2)
                .anySatisfy(anchor -> {
                    assertThat(anchor.anchorDate()).isEqualTo("2026-12-24");
                    assertThat(anchor.previousAnchorDate()).isEqualTo("2026-12-23");
                    assertThat(anchor.previousRootHash()).isEqualTo(hash1);
                });
    }

    @Test
    void reportSnapshotsSubscriptionsAndRunsRoundTrip() {
        PostgresReportSubscriptionStore store =
                new PostgresReportSubscriptionStore(jdbc, new ObjectMapper());
        Instant now = Instant.parse("2026-12-24T00:00:00Z");
        ReportMetrics metrics = new ReportMetrics(
                10, 8, 0.8, 20, 15, 4, 1, 0.75,
                5, 4, 1, 0, 0, 0.8, 0.2, 3, 1, 1, 1);

        RegionReportSnapshot snapshot = new RegionReportSnapshot(
                TENANT, REGION, "Asia/Shanghai", now.minusSeconds(86400), now, now, now, metrics);
        store.saveSnapshot(snapshot);
        assertThat(store.findSnapshot(TENANT, REGION)).get().satisfies(found -> {
            assertThat(found.timezone()).isEqualTo("Asia/Shanghai");
            assertThat(found.summary()).isEqualTo(metrics);
        });
        assertThat(store.findSnapshot(OTHER_TENANT, REGION)).isEmpty();
        assertThat(store.listSnapshots(TENANT)).hasSize(1);

        ReportSubscription subscription = new ReportSubscription(
                "sub-1", TENANT, REGION, "daily", "DAILY", "Asia/Shanghai", "R-1",
                "WEBHOOK", "http://127.0.0.1:18099/hook", true, "operator", "operator",
                now, now, now.plusSeconds(86400), null, null, 1);
        store.saveSubscription(subscription);
        ReportSubscription updated = new ReportSubscription(
                "sub-1", TENANT, REGION, "daily-2", "HOURLY", "UTC", null,
                "LOG", null, false, "operator", "auditor", now, now.plusSeconds(60),
                null, now, "FAILED", 2);
        store.saveSubscription(updated);
        assertThat(store.findSubscription(TENANT, REGION, "sub-1")).get().satisfies(found -> {
            assertThat(found.name()).isEqualTo("daily-2");
            assertThat(found.schedule()).isEqualTo("HOURLY");
            assertThat(found.target()).isNull();
            assertThat(found.enabled()).isFalse();
            assertThat(found.version()).isEqualTo(2);
        });
        assertThat(store.findSubscription(OTHER_TENANT, REGION, "sub-1")).isEmpty();
        assertThat(store.listSubscriptions(TENANT, REGION)).hasSize(1);

        ReportSubscription dueSubscription = new ReportSubscription(
                "sub-due", TENANT, REGION, "due", "HOURLY", "Asia/Shanghai", null,
                "LOG", null, true, "operator", "operator", now, now,
                now.minusSeconds(1), null, null, 1);
        store.saveSubscription(dueSubscription);
        assertThat(store.listDueSubscriptions(now))
                .extracting(ReportSubscription::subscriptionId)
                .containsExactly("sub-due");

        ReportSubscriptionRun run = new ReportSubscriptionRun(
                "run-1", "sub-due", TENANT, REGION, "SCHEDULE", "RETRYING", 1, 3,
                now.plusSeconds(30), now.minusSeconds(3600), now, "Asia/Shanghai",
                now, null, "webhook 返回 HTTP 500", null, "report-subscription-worker",
                now, now);
        store.saveRun(run);
        ReportSubscriptionRun succeeded = new ReportSubscriptionRun(
                "run-1", "sub-due", TENANT, REGION, "SCHEDULE", "SUCCEEDED", 2, 3,
                null, now.minusSeconds(3600), now, "Asia/Shanghai",
                now, now.plusSeconds(10), null, metrics, "report-subscription-worker",
                now, now.plusSeconds(10));
        store.saveRun(succeeded);
        assertThat(store.findRun(TENANT, REGION, "run-1")).get().satisfies(found -> {
            assertThat(found.status()).isEqualTo("SUCCEEDED");
            assertThat(found.attempt()).isEqualTo(2);
            assertThat(found.lastError()).isNull();
            assertThat(found.summary()).isEqualTo(metrics);
        });
        assertThat(store.listRuns(TENANT, REGION, "sub-due")).hasSize(1);
        assertThat(store.listRuns(OTHER_TENANT, REGION, "sub-due")).isEmpty();
        assertThat(store.listDueRetries(now)).isEmpty();

        ReportSubscriptionRun retryDue = new ReportSubscriptionRun(
                "run-2", "sub-due", TENANT, REGION, "MANUAL", "RETRYING", 1, 3,
                now.minusSeconds(1), now.minusSeconds(3600), now, "Asia/Shanghai",
                now, null, "timeout", null, "operator", now, now);
        store.saveRun(retryDue);
        assertThat(store.listDueRetries(now))
                .extracting(ReportSubscriptionRun::runId)
                .containsExactly("run-2");

        store.clear();
        assertThat(store.listSnapshots(TENANT)).isEmpty();
        assertThat(store.listSubscriptions(TENANT, REGION)).isEmpty();
        assertThat(store.listDueRetries(now)).isEmpty();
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
