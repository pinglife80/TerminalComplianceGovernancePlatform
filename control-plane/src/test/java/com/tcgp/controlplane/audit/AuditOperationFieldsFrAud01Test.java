package com.tcgp.controlplane.audit;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.security.Role;
import java.time.Instant;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Test;
import org.slf4j.MDC;

/** FR-AUD-01 操作审计：会话指纹与结构化变更字段的推导、持久化映射与哈希链防篡改。 */
class AuditOperationFieldsFrAud01Test {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final Instant AT = Instant.parse("2026-12-24T00:00:00Z");

    @AfterEach
    void clearMdc() {
        MDC.remove(AuditRequestContext.SESSION_MDC_KEY);
    }

    @Test
    void derivesChangedFieldsFromSnapshotsFrAud01() {
        assertThat(AuditFieldChanges.derive(
                        "priority=10;status=ACTIVE;version=1",
                        "priority=5;status=ACTIVE;version=2"))
                .containsExactly("priority", "version");
        assertThat(AuditFieldChanges.derive(null, "items=1")).containsExactly("items");
        assertThat(AuditFieldChanges.derive("same", "same")).isEmpty();
        assertThat(AuditFieldChanges.derive("before", "after")).containsExactly("state");
        assertThat(AuditFieldChanges.decode(AuditFieldChanges.encode(List.of("priority", "status"))))
                .containsExactly("priority", "status");
    }

    @Test
    void propagatesSessionAndChangedFieldsIntoRecordAndHashFrAud01() {
        MDC.put(AuditRequestContext.SESSION_MDC_KEY, "sess-0123456789abcdef");
        AuditEvent event = new AuditEvent(
                TENANT_ID,
                REGION_ID,
                "alice",
                Set.of(Role.ADMIN),
                "policy.update",
                "policy:p-1",
                "priority=10;status=ACTIVE",
                "priority=5;status=ACTIVE",
                "ALLOW",
                "updated",
                "req-aud-01",
                "vitest",
                AT);
        assertThat(event.sessionId()).isEqualTo("sess-0123456789abcdef");
        assertThat(event.changedFields()).containsExactly("priority");

        AuditRecord record = AuditRecordFactory.create(
                UUID.randomUUID(), event, 1, AuditHashChain.GENESIS_HASH);
        assertThat(record.sessionId()).isEqualTo("sess-0123456789abcdef");
        assertThat(record.changedFields()).containsExactly("priority");
        assertThat(AuditHashChain.computeHash(record)).isEqualTo(record.hash());

        // 篡改会话指纹或剥离变更字段都会导致哈希不匹配。
        AuditRecord strippedSession = new AuditRecord(
                record.id(), record.tenantId(), record.regionId(), record.chainScope(), record.seqNo(),
                record.actor(), record.roles(), record.action(), record.resource(), record.beforeState(),
                record.afterState(), record.decision(), record.reason(), record.requestId(),
                record.userAgent(), null, record.changedFields(), record.at(), record.prevHash(),
                record.hash());
        assertThat(AuditHashChain.computeHash(strippedSession)).isNotEqualTo(record.hash());

        AuditRecord tamperedFields = new AuditRecord(
                record.id(), record.tenantId(), record.regionId(), record.chainScope(), record.seqNo(),
                record.actor(), record.roles(), record.action(), record.resource(), record.beforeState(),
                record.afterState(), record.decision(), record.reason(), record.requestId(),
                record.userAgent(), record.sessionId(), List.of("status"), record.at(),
                record.prevHash(), record.hash());
        assertThat(AuditHashChain.computeHash(tamperedFields)).isNotEqualTo(record.hash());

        // 旧格式记录（无会话/变更字段）仍按历史规范校验通过。
        MDC.remove(AuditRequestContext.SESSION_MDC_KEY);
        AuditRecord legacy = new AuditRecord(
                UUID.randomUUID(), TENANT_ID, REGION_ID, "region:" + REGION_ID, 2, "alice",
                Set.of(Role.AUDITOR), "audit.query", "audit", null, "matched=1", "ALLOW", "req",
                "req-legacy", "ua", AT, record.hash(), null);
        AuditRecord sealed = AuditRecordFactory.create(
                UUID.randomUUID(),
                new AuditEvent(TENANT_ID, REGION_ID, "alice", Set.of(Role.AUDITOR), "audit.query",
                        "audit", null, "matched=1", "ALLOW", "req", "req-legacy", "ua", AT),
                3,
                record.hash());
        assertThat(sealed.sessionId()).isNull();
        assertThat(sealed.changedFields()).containsExactly("matched");
        assertThat(AuditHashChain.computeHash(sealed)).isEqualTo(sealed.hash());
        assertThat(legacy.changedFields()).isEmpty();
    }
}
