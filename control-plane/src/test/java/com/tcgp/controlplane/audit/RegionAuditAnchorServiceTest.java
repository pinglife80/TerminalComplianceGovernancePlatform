package com.tcgp.controlplane.audit;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

class RegionAuditAnchorServiceTest {

    private static final UUID TENANT = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final Instant ANCHORED_AT = Instant.parse("2026-12-24T00:00:00Z");

    private InMemoryRegionAuditAnchorStore store;
    private InMemoryAuditSink auditSink;
    private InMemoryAuditAlertSink alertSink;
    private RegionAuditAnchorService service;

    @BeforeEach
    void setUp() {
        store = new InMemoryRegionAuditAnchorStore();
        auditSink = new InMemoryAuditSink();
        alertSink = new InMemoryAuditAlertSink();
        service = new RegionAuditAnchorService(store, auditSink, alertSink);
    }

    @Test
    void recordsAnchorWritesAuditAndContinuityStatusIsValid() {
        RegionAuditAnchorReport report = anchor("2026-12-24", 3, hash(3), null, null);

        RegionAuditAnchorReport saved = service.record(context(), report);

        assertThat(saved.rootHash()).isEqualTo(hash(3));
        assertThat(auditSink.events()).singleElement().satisfies(event -> {
            assertThat(event.action()).isEqualTo("audit.anchor.report");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.afterState()).contains("anchorDate=2026-12-24").contains("chainLength=3");
        });

        RegionAuditAnchorStatus status = service.status(context());
        assertThat(status.valid()).isTrue();
        assertThat(status.problems()).isEmpty();
        assertThat(status.latestAnchorDate()).isEqualTo("2026-12-24");
        assertThat(status.latestRootHash()).isEqualTo(hash(3));
        assertThat(status.latestChainLength()).isEqualTo(3);
        assertThat(status.anchors()).hasSize(1);
    }

    @Test
    void duplicateSameContentIsIdempotentWithoutNewAudit() {
        service.record(context(), anchor("2026-12-24", 3, hash(3), null, null));
        service.record(context(), anchor("2026-12-24", 3, hash(3), null, null));

        assertThat(auditSink.events()).hasSize(1);
        assertThat(service.status(context()).anchors()).hasSize(1);
    }

    @Test
    void acceptsMultiDayContinuityAndRejectsRollbackOrFork() {
        service.record(context(), anchor("2026-12-23", 3, hash(3), null, null));
        service.record(context(), anchor("2026-12-24", 5, hash(5), "2026-12-23", hash(3)));

        RegionAuditAnchorStatus status = service.status(context());
        assertThat(status.valid()).isTrue();
        assertThat(status.anchors()).hasSize(2);

        assertThatThrownBy(() -> service.record(
                        context(), anchor("2026-12-25", 4, hash(4), "2026-12-24", hash(5))))
                .isInstanceOf(AuditAnchorConflictException.class)
                .hasMessageContaining("链长度");
        assertThat(auditSink.events()).last().satisfies(event -> {
            assertThat(event.action()).isEqualTo("audit.anchor.report");
            assertThat(event.decision()).isEqualTo("DENY");
        });
        assertThat(alertSink.alerts()).isNotEmpty();
        assertThat(alertSink.alerts().get(alertSink.alerts().size() - 1).code())
                .isEqualTo("AUDIT_ANCHOR_CONFLICT");

        assertThatThrownBy(() -> service.record(
                        context(), anchor("2026-12-25", 5, hash(99), "2026-12-24", hash(5))))
                .isInstanceOf(AuditAnchorConflictException.class)
                .hasMessageContaining("同链长度");
        assertThatThrownBy(() -> service.record(
                        context(), anchor("2026-12-25", 6, hash(6), "2026-12-24", hash(99))))
                .isInstanceOf(AuditAnchorConflictException.class)
                .hasMessageContaining("前序锚点根哈希");
        assertThatThrownBy(() -> service.record(
                        context(), anchor("2026-12-25", 6, hash(6), "2026-12-22", hash(5))))
                .isInstanceOf(AuditAnchorConflictException.class)
                .hasMessageContaining("前序锚点日期");
        assertThatThrownBy(() -> service.record(
                        context(), anchor("2026-12-22", 2, hash(2), null, null)))
                .isInstanceOf(AuditAnchorConflictException.class)
                .hasMessageContaining("早于");
    }

    @Test
    void rejectsMissingPreviousAnchorAndInvalidPayloads() {
        assertThatThrownBy(() -> service.record(
                        context(), anchor("2026-12-24", 3, hash(3), "2026-12-23", hash(2))))
                .isInstanceOf(AuditAnchorConflictException.class)
                .hasMessageContaining("缺失前序锚点");

        assertThatThrownBy(() -> service.record(context(), new RegionAuditAnchorReport(
                        TENANT, REGION, "center", "2026-12-24", 1, hash(1), "k", hash(2), null, null, ANCHORED_AT)))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("chainScope");
        assertThatThrownBy(() -> service.record(context(), new RegionAuditAnchorReport(
                        TENANT, REGION, "region:" + REGION, "2026/12/24", 1, hash(1), "k", hash(2), null, null, ANCHORED_AT)))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("anchorDate");
        assertThatThrownBy(() -> service.record(context(), new RegionAuditAnchorReport(
                        TENANT, REGION, "region:" + REGION, "2026-12-24", 1, "abc", "k", hash(2), null, null, ANCHORED_AT)))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("rootHash");
        assertThatThrownBy(() -> service.record(context(), new RegionAuditAnchorReport(
                        TENANT, REGION, "region:" + REGION, "2026-12-24", -1, hash(1), "k", hash(2), null, null, ANCHORED_AT)))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("chainLength");
        assertThatThrownBy(() -> service.record(context(), new RegionAuditAnchorReport(
                        UUID.fromString("44444444-4444-4444-8444-444444444444"),
                        REGION, "region:" + REGION, "2026-12-24", 1, hash(1), "k", hash(2), null, null, ANCHORED_AT)))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("上下文");
    }

    private static RegionAuditAnchorReport anchor(
            String date, long length, String root, String previousDate, String previousRoot) {
        return new RegionAuditAnchorReport(
                TENANT,
                REGION,
                "region:" + REGION,
                date,
                length,
                root,
                "anchors/" + date + "/" + length + ".json",
                hash(length + 10),
                previousDate,
                previousRoot,
                ANCHORED_AT);
    }

    private static String hash(long seed) {
        return String.format("%064x", seed);
    }

    private static TenantContext context() {
        return new TenantContext(
                TENANT,
                REGION,
                "data-plane-audit-archive",
                Set.of(Role.ADMIN),
                "req-anchor-test",
                "data-plane");
    }
}
