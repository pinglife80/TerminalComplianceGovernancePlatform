package com.tcgp.controlplane.audit;

import com.tcgp.controlplane.security.Role;
import java.time.Instant;
import java.util.Set;
import java.util.UUID;

/**
 * 审计链测试夹具：构造带正确前序哈希与记录哈希的链。
 */
final class AuditRecordFixtures {

    static final UUID TENANT = UUID.fromString("11111111-1111-1111-1111-111111111111");
    static final UUID REGION = UUID.fromString("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa");

    private AuditRecordFixtures() {
    }

    static AuditRecord record(long seqNo, String prevHash, String reason, Instant at) {
        return record(TENANT, REGION, seqNo, prevHash, "alice", "rule.release.publish", reason, at);
    }

    static AuditRecord record(
            UUID tenantId,
            UUID regionId,
            long seqNo,
            String prevHash,
            String actor,
            String action,
            String reason,
            Instant at) {
        String chainScope = "region:" + regionId;
        AuditRecord draft = new AuditRecord(
                UUID.randomUUID(),
                tenantId,
                regionId,
                chainScope,
                seqNo,
                actor,
                Set.of(Role.AUDITOR),
                action,
                "rule:R-AUD-1",
                "before",
                "after",
                "SUCCESS",
                reason,
                "req-seed",
                "seed-agent",
                at,
                prevHash,
                null);
        String hash = AuditHashChain.computeHash(draft);
        return new AuditRecord(
                draft.id(),
                draft.tenantId(),
                draft.regionId(),
                draft.chainScope(),
                draft.seqNo(),
                draft.actor(),
                draft.roles(),
                draft.action(),
                draft.resource(),
                draft.beforeState(),
                draft.afterState(),
                draft.decision(),
                draft.reason(),
                draft.requestId(),
                draft.userAgent(),
                draft.at(),
                draft.prevHash(),
                hash);
    }

    static AuditRecord tamperContent(AuditRecord record, String newReason) {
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
                newReason,
                record.requestId(),
                record.userAgent(),
                record.at(),
                record.prevHash(),
                record.hash());
    }
}
