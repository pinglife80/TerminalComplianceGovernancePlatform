package com.tcgp.controlplane.audit;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;

/** 审计链内容、序号、前序哈希及独立头/长度/尾锚点校验。 */
public final class AuditChainVerifier {

    private AuditChainVerifier() {
    }

    public static VerificationReport verify(List<AuditRecord> records) {
        return verifyInternal(records, List.of(), false);
    }

    public static VerificationReport verify(
            List<AuditRecord> records, List<AuditChainAnchor> anchors) {
        return verifyInternal(records, anchors, true);
    }

    private static VerificationReport verifyInternal(
            List<AuditRecord> records, List<AuditChainAnchor> anchors, boolean requireAnchors) {
        Map<String, List<AuditRecord>> chains = new LinkedHashMap<>();
        for (AuditRecord record : records) {
            chains.computeIfAbsent(key(record.tenantId(), record.chainScope()), ignored -> new ArrayList<>())
                    .add(record);
        }
        Map<String, AuditChainAnchor> anchorByChain = new LinkedHashMap<>();
        for (AuditChainAnchor anchor : anchors) {
            anchorByChain.put(key(anchor.tenantId(), anchor.chainScope()), anchor);
        }

        Set<String> keys = new LinkedHashSet<>();
        keys.addAll(chains.keySet());
        keys.addAll(anchorByChain.keySet());
        List<ChainStatus> statuses = new ArrayList<>();
        for (String key : keys) {
            List<AuditRecord> chain = chains.getOrDefault(key, List.of()).stream()
                    .sorted(Comparator.comparingLong(AuditRecord::seqNo))
                    .toList();
            AuditChainAnchor anchor = anchorByChain.get(key);
            statuses.add(verifyChain(chain, anchor, requireAnchors));
        }
        boolean valid = statuses.stream().allMatch(ChainStatus::valid);
        return new VerificationReport(valid, List.copyOf(statuses));
    }

    private static ChainStatus verifyChain(
            List<AuditRecord> chain, AuditChainAnchor anchor, boolean requireAnchor) {
        List<String> problems = new ArrayList<>();
        if (chain.isEmpty()) {
            UUID tenantId = anchor.tenantId();
            String scope = anchor.chainScope();
            if (anchor.expectedLength() > 0) {
                problems.add("整链删除或记录不可见: 锚定长度 " + anchor.expectedLength() + ", 实际 0");
            }
            return new ChainStatus(
                    tenantId,
                    scope,
                    "control-plane",
                    0,
                    AuditHashChain.GENESIS_HASH,
                    problems.isEmpty(),
                    List.copyOf(problems));
        }

        AuditRecord first = chain.get(0);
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
        verifyAnchor(chain, anchor, requireAnchor, problems);
        return new ChainStatus(
                first.tenantId(),
                first.chainScope(),
                "control-plane",
                chain.size(),
                previous.hash(),
                problems.isEmpty(),
                List.copyOf(problems));
    }

    private static void verifyAnchor(
            List<AuditRecord> chain,
            AuditChainAnchor anchor,
            boolean requireAnchor,
            List<String> problems) {
        if (anchor == null) {
            if (requireAnchor) {
                problems.add("独立链锚点缺失");
            }
            return;
        }
        AuditRecord first = chain.get(0);
        AuditRecord last = chain.get(chain.size() - 1);
        if (chain.size() != anchor.expectedLength()) {
            problems.add("链长度与独立锚点不符: 期望 " + anchor.expectedLength() + ", 实际 " + chain.size());
        }
        if (!Long.valueOf(first.seqNo()).equals(anchor.headSeqNo())
                || !first.hash().equals(anchor.headHash())) {
            problems.add("链头与独立锚点不符");
        }
        if (!Long.valueOf(last.seqNo()).equals(anchor.tailSeqNo())
                || !last.hash().equals(anchor.tailHash())) {
            problems.add("链尾与独立锚点不符，可能发生尾部删除或篡改");
        }
    }

    private static String key(UUID tenantId, String chainScope) {
        return tenantId + "|" + chainScope;
    }

    public record ChainStatus(
            UUID tenantId,
            String chainScope,
            String source,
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
