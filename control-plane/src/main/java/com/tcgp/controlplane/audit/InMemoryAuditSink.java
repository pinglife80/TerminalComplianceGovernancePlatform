package com.tcgp.controlplane.audit;

import java.time.Instant;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.UUID;
import org.springframework.stereotype.Component;

/**
 * 开发桩内存审计实现：按 {@code (tenant_id, chain_scope)} 分链，
 * 链内序号单调递增并固化前序哈希，同时供集成测试断言越权审计已记录。
 */
@Component
public class InMemoryAuditSink implements AuditSink, AuditQueryPort {

    private final Map<String, List<AuditRecord>> chains = new LinkedHashMap<>();
    private final List<AuditRecord> records = new ArrayList<>();

    @Override
    public synchronized void record(AuditEvent event) {
        Objects.requireNonNull(event, "event");
        String chainScope = event.chainScope();
        String chainKey = chainKey(event.tenantId(), chainScope);
        List<AuditRecord> chain = chains.computeIfAbsent(chainKey, ignored -> new ArrayList<>());
        AuditRecord last = chain.isEmpty() ? null : chain.get(chain.size() - 1);
        long seqNo = last == null ? 1 : last.seqNo() + 1;
        String prevHash = last == null ? AuditHashChain.GENESIS_HASH : last.hash();

        AuditRecord draft = new AuditRecord(
                UUID.randomUUID(),
                event.tenantId(),
                event.regionId(),
                chainScope,
                seqNo,
                event.actor(),
                event.roles(),
                event.action(),
                event.resource(),
                event.beforeState(),
                event.afterState(),
                event.decision(),
                event.reason(),
                event.requestId(),
                event.userAgent(),
                event.at() == null ? Instant.now() : event.at(),
                prevHash,
                null);
        AuditRecord stored = withHash(draft, AuditHashChain.computeHash(draft));
        chain.add(stored);
        records.add(stored);
    }

    public List<AuditEvent> events() {
        return records().stream().map(AuditRecord::toEvent).toList();
    }

    @Override
    public synchronized List<AuditRecord> records() {
        return List.copyOf(records);
    }

    @Override
    public synchronized List<AuditRecord> records(UUID tenantId, UUID regionId) {
        String scope = scopeOf(regionId);
        return records.stream()
                .filter(record -> record.tenantId().equals(tenantId))
                .filter(record -> record.chainScope().equals(scope))
                .toList();
    }

    @Override
    public synchronized AuditQueryResult query(AuditQuery query) {
        String scope = scopeOf(query.regionId());
        List<AuditRecord> matched = records.stream()
                .filter(record -> record.tenantId().equals(query.tenantId()))
                .filter(record -> record.chainScope().equals(scope))
                .filter(record -> query.from() == null || !record.at().isBefore(query.from()))
                .filter(record -> query.to() == null || !record.at().isAfter(query.to()))
                .filter(record -> matches(record.actor(), query.actor()))
                .filter(record -> matches(record.action(), query.action()))
                .filter(record -> matches(record.resource(), query.resource()))
                .toList();
        int fromIndex = Math.min((query.page() - 1) * query.pageSize(), matched.size());
        int toIndex = Math.min(fromIndex + query.pageSize(), matched.size());
        return new AuditQueryResult(
                matched.subList(fromIndex, toIndex), matched.size(), query.page(), query.pageSize());
    }

    @Override
    public synchronized Set<UUID> tenantIds() {
        Set<UUID> tenants = new LinkedHashSet<>();
        for (AuditRecord record : records) {
            tenants.add(record.tenantId());
        }
        return Set.copyOf(tenants);
    }

    public synchronized void clear() {
        chains.clear();
        records.clear();
    }

    private static boolean matches(String value, String expected) {
        return expected == null || expected.isBlank() || expected.equals(value);
    }

    private static String chainKey(UUID tenantId, String chainScope) {
        return tenantId + "|" + chainScope;
    }

    private static String scopeOf(UUID regionId) {
        return regionId == null ? "center" : "region:" + regionId;
    }

    private static AuditRecord withHash(AuditRecord draft, String hash) {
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
}
