package com.tcgp.controlplane.audit;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.audit.AuditChainVerifier.VerificationReport;
import com.tcgp.controlplane.security.Role;
import java.time.Instant;
import java.time.temporal.ChronoUnit;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.Test;

class AuditChainVerifierTest {

    private static final Instant AT = Instant.parse("2026-01-01T00:00:00Z");

    @Test
    void validChainPassesVerification() {
        AuditRecord first = AuditRecordFixtures.record(
                1, AuditHashChain.GENESIS_HASH, "first", AT);
        AuditRecord second = AuditRecordFixtures.record(2, first.hash(), "second", AT);

        VerificationReport report = AuditChainVerifier.verify(List.of(first, second));

        assertThat(report.valid()).isTrue();
        assertThat(report.chains()).singleElement().satisfies(chain -> {
            assertThat(chain.length()).isEqualTo(2);
            assertThat(chain.rootHash()).isEqualTo(second.hash());
            assertThat(chain.problems()).isEmpty();
        });
    }

    @Test
    void tamperedContentIsDetectedByHashMismatch() {
        AuditRecord first = AuditRecordFixtures.record(
                1, AuditHashChain.GENESIS_HASH, "first", AT);
        AuditRecord second = AuditRecordFixtures.record(2, first.hash(), "second", AT);
        AuditRecord tampered = AuditRecordFixtures.tamperContent(second, "tampered");

        VerificationReport report = AuditChainVerifier.verify(List.of(first, tampered));

        assertThat(report.valid()).isFalse();
        assertThat(report.chains()).singleElement().satisfies(chain -> {
            assertThat(chain.valid()).isFalse();
            assertThat(chain.problems()).anyMatch(problem -> problem.contains("hash 不匹配"));
        });
    }

    @Test
    void brokenPrevHashAndSequenceGapAreDetected() {
        AuditRecord first = AuditRecordFixtures.record(
                1, AuditHashChain.GENESIS_HASH, "first", AT);
        AuditRecord broken = AuditRecordFixtures.record(
                3, AuditHashChain.GENESIS_HASH, "broken", AT);

        VerificationReport report = AuditChainVerifier.verify(List.of(first, broken));

        assertThat(report.valid()).isFalse();
        assertThat(report.chains()).singleElement().satisfies(chain -> {
            assertThat(chain.problems()).anyMatch(problem -> problem.contains("seq_no 不连续"));
            assertThat(chain.problems()).anyMatch(problem -> problem.contains("prev_hash 断裂"));
        });
    }

    @Test
    void tailDeletionIsDetectedByIndependentAnchor_STD_DATA_001_9() {
        AuditRecord first = AuditRecordFixtures.record(
                1, AuditHashChain.GENESIS_HASH, "first", AT);
        AuditRecord second = AuditRecordFixtures.record(2, first.hash(), "second", AT);
        List<AuditRecord> complete = List.of(first, second);

        VerificationReport report = AuditChainVerifier.verify(
                List.of(first), List.of(anchor(complete)));

        assertThat(report.valid()).isFalse();
        assertThat(report.chains().get(0).problems())
                .anyMatch(problem -> problem.contains("链长度与独立锚点不符"))
                .anyMatch(problem -> problem.contains("链尾与独立锚点不符"));
    }

    @Test
    void wholeChainDeletionIsDetectedWithoutAnyRemainingRecord_STD_DATA_001_9() {
        AuditRecord first = AuditRecordFixtures.record(
                1, AuditHashChain.GENESIS_HASH, "first", AT);
        List<AuditRecord> complete = List.of(first);

        VerificationReport report = AuditChainVerifier.verify(List.of(), List.of(anchor(complete)));

        assertThat(report.valid()).isFalse();
        assertThat(report.chains()).singleElement().satisfies(chain -> {
            assertThat(chain.length()).isZero();
            assertThat(chain.problems()).anyMatch(problem -> problem.contains("整链删除"));
        });
    }

    @Test
    void auditQueryWithNanosecondEventTimeSurvivesPostgresMicrosecondRoundTrip_STD_DATA_001_9() {
        Instant eventTime = Instant.parse("2026-12-22T02:39:55.216253261Z");
        AuditEvent event = new AuditEvent(
                AuditRecordFixtures.TENANT,
                AuditRecordFixtures.REGION,
                "staging-smoke",
                Set.of(Role.ADMIN),
                "audit.query",
                "audit",
                null,
                "matched=3",
                "ALLOW",
                "reason",
                "req-1",
                "curl/8.5.0",
                eventTime);

        AuditRecord record = AuditRecordFactory.create(
                UUID.randomUUID(), event, 1, AuditHashChain.GENESIS_HASH);
        AuditRecord reloaded = withAt(record, record.at().truncatedTo(ChronoUnit.MICROS));

        assertThat(reloaded.at()).isEqualTo(record.at());
        assertThat(AuditHashChain.computeHash(reloaded)).isEqualTo(reloaded.hash());
        assertThat(AuditChainVerifier.verify(List.of(reloaded)).valid()).isTrue();
    }

    private static AuditRecord withAt(AuditRecord record, Instant at) {
        return new AuditRecord(
                record.id(),
                record.tenantId(),
                record.regionId(),
                record.chainScope(),
                record.seqNo(),
                record.actor(),
                record.roles(),
                record.action(),
                record.resource(),
                record.beforeState(),
                record.afterState(),
                record.decision(),
                record.reason(),
                record.requestId(),
                record.userAgent(),
                record.sessionId(),
                record.changedFields(),
                at,
                record.prevHash(),
                record.hash());
    }

    private static AuditChainAnchor anchor(List<AuditRecord> chain) {
        AuditRecord first = chain.get(0);
        AuditRecord last = chain.get(chain.size() - 1);
        return new AuditChainAnchor(
                first.tenantId(),
                first.regionId(),
                first.chainScope(),
                first.seqNo(),
                first.hash(),
                chain.size(),
                last.seqNo(),
                last.hash());
    }
}
