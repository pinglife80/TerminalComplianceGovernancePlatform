package com.tcgp.controlplane.audit;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/**
 * 仅供测试和 demo 的内存审计实现，按 {@code (tenant_id, chain_scope)} 分链。
 */
@Component("auditChainSink")
@ConditionalOnProperty(name = "tcgp.audit.store", havingValue = "memory")
public class InMemoryAuditSink implements AuditSink, AuditQueryPort {

    private final Map<String, List<AuditRecord>> chains = new LinkedHashMap<>();
    private final Map<String, AuditChainAnchor> anchors = new LinkedHashMap<>();
    private final List<AuditRecord> records = new ArrayList<>();

    @Override
    public synchronized AuditWriteResult record(UUID eventId, AuditEvent event) {
        Objects.requireNonNull(eventId, "eventId");
        Objects.requireNonNull(event, "event");
        if (records.stream().anyMatch(record -> record.id().equals(eventId))) {
            return new AuditWriteResult(eventId, AuditWriteResult.Status.PERSISTED);
        }

        String chainScope = event.chainScope();
        String chainKey = chainKey(event.tenantId(), chainScope);
        List<AuditRecord> chain = chains.computeIfAbsent(chainKey, ignored -> new ArrayList<>());
        AuditRecord last = chain.isEmpty() ? null : chain.get(chain.size() - 1);
        long seqNo = last == null ? 1 : last.seqNo() + 1;
        String prevHash = last == null ? AuditHashChain.GENESIS_HASH : last.hash();
        AuditRecord stored = AuditRecordFactory.create(eventId, event, seqNo, prevHash);
        chain.add(stored);
        records.add(stored);
        anchors.put(chainKey, new AuditChainAnchor(
                stored.tenantId(),
                stored.regionId(),
                stored.chainScope(),
                chain.get(0).seqNo(),
                chain.get(0).hash(),
                chain.size(),
                stored.seqNo(),
                stored.hash()));
        return new AuditWriteResult(eventId, AuditWriteResult.Status.PERSISTED);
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
    public synchronized List<AuditChainAnchor> anchors() {
        return List.copyOf(anchors.values());
    }

    @Override
    public synchronized List<AuditChainAnchor> anchors(UUID tenantId, UUID regionId) {
        String scope = scopeOf(regionId);
        return anchors.values().stream()
                .filter(anchor -> anchor.tenantId().equals(tenantId))
                .filter(anchor -> anchor.chainScope().equals(scope))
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
                .filter(record -> query.decision() == null || query.decision().isBlank()
                        || (record.decision() != null
                                && query.decision().trim().equalsIgnoreCase(record.decision().trim())))
                .filter(record -> matchesKeyword(record, query.keyword()))
                .sorted(Comparator.comparing(AuditRecord::at)
                        .reversed()
                        .thenComparing(AuditRecord::seqNo, Comparator.reverseOrder()))
                .toList();
        int limit = query.effectiveLimit();
        long offset = query.offset();
        int fromIndex = (int) Math.min(offset, matched.size());
        int toIndex = (int) Math.min((long) fromIndex + limit, matched.size());
        String nextCursor = toIndex < matched.size() ? AuditQuery.encodeCursor(toIndex) : null;
        return new AuditQueryResult(
                matched.subList(fromIndex, toIndex),
                matched.size(),
                query.resultPage(offset),
                limit,
                nextCursor,
                query.limit());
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
        anchors.clear();
        records.clear();
    }

    private static boolean matches(String value, String expected) {
        return expected == null || expected.isBlank() || expected.equals(value);
    }

    private static boolean matchesKeyword(AuditRecord record, String keyword) {
        if (keyword == null || keyword.isBlank()) {
            return true;
        }
        String term = keyword.trim().toLowerCase();
        for (String part : new String[] {
            record.actor(),
            record.action(),
            record.resource(),
            record.decision(),
            record.reason(),
            record.beforeState(),
            record.afterState(),
            record.requestId()
        }) {
            if (part != null && part.toLowerCase().contains(term)) {
                return true;
            }
        }
        return false;
    }

    private static String chainKey(UUID tenantId, String chainScope) {
        return tenantId + "|" + chainScope;
    }

    private static String scopeOf(UUID regionId) {
        return regionId == null ? "center" : "region:" + regionId;
    }
}
