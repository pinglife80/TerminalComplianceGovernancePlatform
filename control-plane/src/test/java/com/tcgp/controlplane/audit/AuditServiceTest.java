package com.tcgp.controlplane.audit;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.AuditChainVerifier.VerificationReport;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.bff.DataPlaneClient.RegionAuditChainVerification;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.Test;

class AuditServiceTest {

    private static final UUID TENANT = AuditRecordFixtures.TENANT;
    private static final UUID REGION = AuditRecordFixtures.REGION;
    private static final Instant AT = Instant.parse("2026-01-01T00:00:00Z");

    @Test
    void verificationRaisesAlertWhenChainIsTampered() {
        AuditRecord first = AuditRecordFixtures.record(
                1, AuditHashChain.GENESIS_HASH, "first", AT);
        AuditRecord tampered = AuditRecordFixtures.tamperContent(
                AuditRecordFixtures.record(2, first.hash(), "second", AT), "tampered");
        InMemoryAuditAlertSink alerts = new InMemoryAuditAlertSink();
        AuditService service = new AuditService(
                new FixedAuditQueryPort(List.of(first, tampered)),
                new NoopAuditSink(),
                alerts,
                dataPlaneClient(true, 1));

        VerificationReport report = service.verify(context());

        assertThat(report.valid()).isFalse();
        assertThat(alerts.alerts()).singleElement().satisfies(alert -> {
            assertThat(alert.code()).isEqualTo("AUDIT_CHAIN_TAMPERED");
            assertThat(alert.severity()).isEqualTo("CRITICAL");
            assertThat(alert.tenantId()).isEqualTo(TENANT);
            assertThat(alert.chainScope()).isEqualTo("region:" + REGION);
        });
        assertThat(report.chains())
                .extracting(AuditChainVerifier.ChainStatus::source)
                .containsExactly("control-plane", "data-plane");
    }

    @Test
    void verificationOfValidChainRaisesNoAlert() {
        AuditRecord first = AuditRecordFixtures.record(
                1, AuditHashChain.GENESIS_HASH, "first", AT);
        AuditRecord second = AuditRecordFixtures.record(2, first.hash(), "second", AT);
        InMemoryAuditAlertSink alerts = new InMemoryAuditAlertSink();
        AuditService service = new AuditService(
                new FixedAuditQueryPort(List.of(first, second)),
                new NoopAuditSink(),
                alerts,
                dataPlaneClient(true, 1));

        VerificationReport report = service.verify(context());

        assertThat(report.valid()).isTrue();
        assertThat(alerts.alerts()).isEmpty();
    }

    @Test
    void emptyControlPlaneChainDoesNotHideBrokenRegionChain() {
        InMemoryAuditAlertSink alerts = new InMemoryAuditAlertSink();
        AuditService service = new AuditService(
                new FixedAuditQueryPort(List.of()),
                new NoopAuditSink(),
                alerts,
                dataPlaneClient(false, 3));

        VerificationReport report = service.verify(context());

        assertThat(report.valid()).isFalse();
        assertThat(report.chains()).anySatisfy(status -> {
            assertThat(status.source()).isEqualTo("control-plane");
            assertThat(status.length()).isZero();
        });
        assertThat(report.chains()).anySatisfy(status -> {
            assertThat(status.source()).isEqualTo("data-plane");
            assertThat(status.length()).isEqualTo(3);
            assertThat(status.valid()).isFalse();
        });
        assertThat(alerts.alerts()).singleElement()
                .satisfies(alert -> assertThat(alert.chainScope()).isEqualTo("region:" + REGION));
    }

    @Test
    void traceIdMatchesControlPlaneRequestIdAndMergesAllRegionPages_FR_AUD_03() {
        AuditRecord control = new AuditRecord(
                UUID.fromString("00000000-0000-0000-0000-000000000001"),
                TENANT,
                REGION,
                "region:" + REGION,
                1,
                "alice",
                Set.of(Role.AUDITOR),
                "rule.release.publish",
                "rule:R-TRACE",
                "before",
                "after",
                "ALLOW",
                "trace match",
                "trace-abc",
                "agent",
                AT,
                AuditHashChain.GENESIS_HASH,
                null);
        List<DataPlaneClient.RegionAuditRecord> page1 = new ArrayList<>();
        List<DataPlaneClient.RegionAuditRecord> page2 = new ArrayList<>();
        for (int index = 0; index < 250; index++) {
            DataPlaneClient.RegionAuditRecord record = new DataPlaneClient.RegionAuditRecord(
                    UUID.randomUUID().toString(),
                    TENANT.toString(),
                    REGION.toString(),
                    "region:" + REGION,
                    index + 1,
                    "alice",
                    "rule.release.publish",
                    "rule:R-TRACE",
                    null,
                    null,
                    "SUCCESS",
                    "trace-abc",
                    AuditHashChain.GENESIS_HASH,
                    "hash-" + index,
                    AT.plusSeconds(index));
            if (index < 200) {
                page1.add(record);
            } else {
                page2.add(record);
            }
        }
        DataPlaneClient client = mock(DataPlaneClient.class);
        when(client.listAuditRecords(
                        any(),
                        eq(TENANT),
                        eq(REGION),
                        anyInt(),
                        eq(200),
                        any(),
                        eq("rule.release.publish"),
                        any(),
                        eq("trace-abc"),
                        any(),
                        any(),
                        any(),
                        any(),
                        any()))
                .thenAnswer(invocation -> {
                    int page = invocation.getArgument(3);
                    List<DataPlaneClient.RegionAuditRecord> items =
                            page == 1 ? page1 : page == 2 ? page2 : List.of();
                    return new DataPlaneClient.DataPlanePage<>(items, page, 200, 250);
                });
        AuditService service = new AuditService(
                new FixedAuditQueryPort(List.of(control)),
                new NoopAuditSink(),
                new InMemoryAuditAlertSink(),
                client);
        AuditQuery query = new AuditQuery(
                TENANT, REGION, null, null, null, "rule.release.publish", null,
                null, null, 1, 50, null, 50);

        AuditQueryResult first = service.query(context(), query, "trace-abc", null);
        assertThat(first.total()).isEqualTo(251);
        assertThat(first.records()).hasSize(50);
        assertThat(first.nextCursor()).isNotBlank();
        assertThat(first.records())
                .filteredOn(record -> "rule:R-TRACE".equals(record.resource()))
                .isNotEmpty();

        AuditQuery nextQuery = new AuditQuery(
                TENANT, REGION, null, null, null, "rule.release.publish", null,
                null, null, 1, 50, first.nextCursor(), 50);
        AuditQueryResult second = service.query(context(), nextQuery, "trace-abc", null);
        assertThat(second.total()).isEqualTo(251);
        assertThat(second.records()).hasSize(50);
        assertThat(second.records())
                .extracting(AuditRecord::id)
                .doesNotContainAnyElementsOf(
                        first.records().stream().map(AuditRecord::id).toList());
        // 控制面 requestId 与 traceId 统一匹配，分页稳定且总数一致（无 50×200 截断）。
        AuditQueryResult replay = service.query(context(), query, "trace-abc", null);
        assertThat(replay.records())
                .extracting(AuditRecord::id)
                .containsExactlyElementsOf(first.records().stream().map(AuditRecord::id).toList());
        assertThat(replay.total()).isEqualTo(251);
    }

    private static DataPlaneClient dataPlaneClient(boolean regionValid, long regionLength) {
        DataPlaneClient client = mock(DataPlaneClient.class);
        when(client.verifyAuditChain(any(), eq(TENANT), eq(REGION)))
                .thenReturn(new RegionAuditChainVerification(
                        regionValid,
                        "region:" + REGION,
                        regionLength,
                        AuditHashChain.GENESIS_HASH,
                        regionValid ? List.of() : List.of("hash 不匹配: seq=1")));
        return client;
    }

    private static TenantContext context() {
        return new TenantContext(
                TENANT, REGION, "auditor", Set.of(Role.AUDITOR), "req-1", "test-agent");
    }

    private record FixedAuditQueryPort(List<AuditRecord> stored) implements AuditQueryPort {

        @Override
        public List<AuditRecord> records() {
            return stored;
        }

        @Override
        public List<AuditRecord> records(UUID tenantId, UUID regionId) {
            return stored;
        }

        @Override
        public List<AuditChainAnchor> anchors() {
            if (stored.isEmpty()) {
                return List.of();
            }
            AuditRecord first = stored.get(0);
            AuditRecord last = stored.get(stored.size() - 1);
            return List.of(new AuditChainAnchor(
                    first.tenantId(),
                    first.regionId(),
                    first.chainScope(),
                    first.seqNo(),
                    first.hash(),
                    stored.size(),
                    last.seqNo(),
                    last.hash()));
        }

        @Override
        public List<AuditChainAnchor> anchors(UUID tenantId, UUID regionId) {
            return anchors();
        }

        @Override
        public AuditQueryResult query(AuditQuery query) {
            return new AuditQueryResult(stored, stored.size(), query.page(), query.pageSize());
        }

        @Override
        public Set<UUID> tenantIds() {
            return Set.of(TENANT);
        }
    }

    private static final class NoopAuditSink implements AuditSink {

        @Override
        public AuditWriteResult record(UUID eventId, AuditEvent event) {
            return new AuditWriteResult(eventId, AuditWriteResult.Status.PERSISTED);
        }
    }
}
