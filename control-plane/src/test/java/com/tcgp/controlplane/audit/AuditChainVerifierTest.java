package com.tcgp.controlplane.audit;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.audit.AuditChainVerifier.VerificationReport;
import java.time.Instant;
import java.util.List;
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
}
