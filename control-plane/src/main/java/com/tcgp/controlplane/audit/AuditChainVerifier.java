package com.tcgp.controlplane.audit;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;

/**
 * 审计链完整性校验：序号连续、前序哈希连续、记录哈希可复算。
 */
public final class AuditChainVerifier {

    private AuditChainVerifier() {
    }

    public static VerificationReport verify(List<AuditRecord> records) {
        Map<String, List<AuditRecord>> chains = new LinkedHashMap<>();
        for (AuditRecord record : records) {
            String key = record.tenantId() + "|" + record.chainScope();
            chains.computeIfAbsent(key, ignored -> new ArrayList<>()).add(record);
        }

        List<ChainStatus> statuses = new ArrayList<>();
        for (List<AuditRecord> chain : chains.values()) {
            statuses.add(verifyChain(chain));
        }
        boolean valid = statuses.stream().allMatch(ChainStatus::valid);
        return new VerificationReport(valid, List.copyOf(statuses));
    }

    private static ChainStatus verifyChain(List<AuditRecord> chain) {
        AuditRecord first = chain.get(0);
        List<String> problems = new ArrayList<>();
        long expectedSeq = 1;
        AuditRecord previous = null;
        for (AuditRecord record : chain) {
            if (record.seqNo() != expectedSeq) {
                problems.add("seq_no 不连续: 期望 " + expectedSeq + ", 实际 " + record.seqNo());
            }
            if (previous == null) {
                if (!AuditHashChain.GENESIS_HASH.equals(record.prevHash())) {
                    problems.add("链首 prev_hash 非全零: seq=" + record.seqNo());
                }
            } else if (!previous.hash().equals(record.prevHash())) {
                problems.add("prev_hash 断裂: seq=" + record.seqNo());
            }
            try {
                String recomputed = AuditHashChain.computeHash(record);
                if (!recomputed.equals(record.hash())) {
                    problems.add("hash 不匹配: seq=" + record.seqNo());
                }
            } catch (IllegalArgumentException ex) {
                problems.add("hash 非法: seq=" + record.seqNo() + ", " + ex.getMessage());
            }
            expectedSeq = record.seqNo() + 1;
            previous = record;
        }
        String rootHash = previous == null ? AuditHashChain.GENESIS_HASH : previous.hash();
        return new ChainStatus(
                first.tenantId(),
                first.chainScope(),
                chain.size(),
                rootHash,
                problems.isEmpty(),
                List.copyOf(problems));
    }

    public record ChainStatus(
            UUID tenantId,
            String chainScope,
            long length,
            String rootHash,
            boolean valid,
            List<String> problems) {
    }

    public record VerificationReport(boolean valid, List<ChainStatus> chains) {

        public VerificationReport {
            chains = chains == null ? List.of() : List.copyOf(chains);
        }
    }
}
