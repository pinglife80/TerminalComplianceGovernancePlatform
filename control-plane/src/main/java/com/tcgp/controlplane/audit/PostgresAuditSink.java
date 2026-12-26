package com.tcgp.controlplane.audit;

import com.tcgp.controlplane.security.Role;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Comparator;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import java.util.stream.Collectors;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Component;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.support.TransactionTemplate;

/** 共享 PostgreSQL 审计链仓储；链锚点行锁保证多副本序号唯一且连续。 */
@Component("auditChainSink")
@ConditionalOnProperty(name = "tcgp.audit.store", havingValue = "postgres", matchIfMissing = true)
public class PostgresAuditSink implements AuditSink, AuditQueryPort {

    private static final String RECORD_COLUMNS = """
            id, tenant_id, region_id, chain_scope, seq_no, actor, roles, action, resource,
            before_state, after_state, decision, reason, request_id, user_agent, session_id,
            changed_fields, occurred_at, prev_hash, hash
            """;
    private static final String ANCHOR_COLUMNS = """
            tenant_id, region_id, chain_scope, head_seq_no, head_hash, expected_length,
            tail_seq_no, tail_hash
            """;

    private final JdbcTemplate jdbc;
    private final TransactionTemplate transactions;
    private final RowMapper<AuditRecord> recordMapper = this::mapRecord;
    private final RowMapper<AuditChainAnchor> anchorMapper = this::mapAnchor;

    public PostgresAuditSink(JdbcTemplate jdbc, PlatformTransactionManager transactionManager) {
        this.jdbc = jdbc;
        this.transactions = new TransactionTemplate(transactionManager);
    }

    @Override
    public AuditWriteResult record(UUID eventId, AuditEvent event) {
        transactions.executeWithoutResult(ignored -> append(eventId, event));
        return new AuditWriteResult(eventId, AuditWriteResult.Status.PERSISTED);
    }

    private void append(UUID eventId, AuditEvent event) {
        AuditChainAnchor anchor = lockAnchor(event);
        long seqNo = anchor.tailSeqNo() == null ? 1 : anchor.tailSeqNo() + 1;
        String prevHash = anchor.tailHash() == null ? AuditHashChain.GENESIS_HASH : anchor.tailHash();
        AuditRecord record = AuditRecordFactory.create(eventId, event, seqNo, prevHash);
        int inserted = jdbc.update(
                """
                INSERT INTO audit_record (
                    id, tenant_id, region_id, chain_scope, seq_no, actor, roles, action, resource,
                    before_state, after_state, decision, reason, request_id, user_agent, session_id,
                    changed_fields, occurred_at, prev_hash, hash)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT (id) DO NOTHING
                """,
                record.id(),
                record.tenantId(),
                record.regionId(),
                record.chainScope(),
                record.seqNo(),
                record.actor(),
                roles(record.roles()),
                record.action(),
                record.resource(),
                record.beforeState(),
                record.afterState(),
                record.decision(),
                record.reason(),
                record.requestId(),
                record.userAgent(),
                record.sessionId(),
                AuditFieldChanges.encode(record.changedFields()),
                timestamp(record.at()),
                record.prevHash(),
                record.hash());
        if (inserted == 0) {
            return;
        }
        jdbc.update(
                """
                UPDATE audit_chain_anchor
                SET head_seq_no = CASE WHEN expected_length = 0 THEN ? ELSE head_seq_no END,
                    head_hash = CASE WHEN expected_length = 0 THEN ? ELSE head_hash END,
                    expected_length = expected_length + 1,
                    tail_seq_no = ?,
                    tail_hash = ?,
                    updated_at = now()
                WHERE tenant_id = ? AND chain_scope = ?
                """,
                record.seqNo(),
                record.hash(),
                record.seqNo(),
                record.hash(),
                record.tenantId(),
                record.chainScope());
    }

    private AuditChainAnchor lockAnchor(AuditEvent event) {
        jdbc.update(
                """
                INSERT INTO audit_chain_anchor (
                    tenant_id, region_id, chain_scope, expected_length)
                VALUES (?, ?, ?, 0)
                ON CONFLICT (tenant_id, chain_scope) DO NOTHING
                """,
                event.tenantId(), event.regionId(), event.chainScope());
        return jdbc.queryForObject(
                """
                SELECT tenant_id, region_id, chain_scope, head_seq_no, head_hash, expected_length,
                       tail_seq_no, tail_hash
                FROM audit_chain_anchor
                WHERE tenant_id = ? AND chain_scope = ?
                FOR UPDATE
                """,
                anchorMapper,
                event.tenantId(),
                event.chainScope());
    }

    @Override
    public List<AuditRecord> records() {
        return jdbc.query(
                "SELECT " + RECORD_COLUMNS + " FROM audit_record"
                        + " ORDER BY tenant_id, chain_scope, seq_no",
                recordMapper);
    }

    @Override
    public List<AuditRecord> records(UUID tenantId, UUID regionId) {
        return jdbc.query(
                "SELECT " + RECORD_COLUMNS + " FROM audit_record"
                        + " WHERE tenant_id = ? AND chain_scope = ? ORDER BY seq_no",
                recordMapper,
                tenantId,
                scopeOf(regionId));
    }

    @Override
    public List<AuditChainAnchor> anchors() {
        return jdbc.query(
                "SELECT " + ANCHOR_COLUMNS + " FROM audit_chain_anchor"
                        + " ORDER BY tenant_id, chain_scope",
                anchorMapper);
    }

    @Override
    public List<AuditChainAnchor> anchors(UUID tenantId, UUID regionId) {
        return jdbc.query(
                "SELECT " + ANCHOR_COLUMNS + " FROM audit_chain_anchor"
                        + " WHERE tenant_id = ? AND chain_scope = ?",
                anchorMapper,
                tenantId,
                scopeOf(regionId));
    }

    @Override
    public AuditQueryResult query(AuditQuery query) {
        StringBuilder where = new StringBuilder(" WHERE tenant_id = ? AND chain_scope = ?");
        List<Object> arguments = new ArrayList<>();
        arguments.add(query.tenantId());
        arguments.add(scopeOf(query.regionId()));
        addFilter(where, arguments, "occurred_at >= ?", query.from());
        addFilter(where, arguments, "occurred_at <= ?", query.to());
        addFilter(where, arguments, "actor = ?", query.actor());
        addFilter(where, arguments, "action = ?", query.action());
        addFilter(where, arguments, "resource = ?", query.resource());
        if (query.decision() != null && !query.decision().isBlank()) {
            where.append(" AND LOWER(decision) = LOWER(?)");
            arguments.add(query.decision().trim());
        }
        if (query.keyword() != null && !query.keyword().isBlank()) {
            String pattern = "%" + escapeLike(query.keyword().trim().toLowerCase()) + "%";
            where.append(" AND (LOWER(COALESCE(actor, '')) LIKE ? ESCAPE '\\'"
                    + " OR LOWER(COALESCE(action, '')) LIKE ? ESCAPE '\\'"
                    + " OR LOWER(COALESCE(resource, '')) LIKE ? ESCAPE '\\'"
                    + " OR LOWER(COALESCE(decision, '')) LIKE ? ESCAPE '\\'"
                    + " OR LOWER(COALESCE(reason, '')) LIKE ? ESCAPE '\\'"
                    + " OR LOWER(COALESCE(before_state, '')) LIKE ? ESCAPE '\\'"
                    + " OR LOWER(COALESCE(after_state, '')) LIKE ? ESCAPE '\\'"
                    + " OR LOWER(COALESCE(request_id, '')) LIKE ? ESCAPE '\\')");
            for (int index = 0; index < 8; index++) {
                arguments.add(pattern);
            }
        }

        Long total = jdbc.queryForObject(
                "SELECT count(*) FROM audit_record" + where, Long.class, arguments.toArray());
        int limit = query.effectiveLimit();
        long offset = query.offset();
        List<Object> pageArguments = new ArrayList<>(arguments);
        pageArguments.add(limit);
        pageArguments.add(offset);
        List<AuditRecord> records = jdbc.query(
                "SELECT " + RECORD_COLUMNS + " FROM audit_record" + where
                        + " ORDER BY occurred_at DESC, seq_no DESC LIMIT ? OFFSET ?",
                recordMapper,
                pageArguments.toArray());
        long totalCount = total == null ? 0 : total;
        long nextOffset = offset + records.size();
        String nextCursor = nextOffset < totalCount ? AuditQuery.encodeCursor(nextOffset) : null;
        return new AuditQueryResult(
                records,
                totalCount,
                query.resultPage(offset),
                limit,
                nextCursor,
                query.limit());
    }

    @Override
    public Set<UUID> tenantIds() {
        return new LinkedHashSet<>(jdbc.queryForList(
                "SELECT DISTINCT tenant_id FROM audit_record ORDER BY tenant_id", UUID.class));
    }

    private static String escapeLike(String value) {
        return value.replace("\\", "\\\\").replace("%", "\\%").replace("_", "\\_");
    }

    private static void addFilter(
            StringBuilder where, List<Object> arguments, String condition, Object value) {
        if (value instanceof String text && text.isBlank()) {
            return;
        }
        if (value != null) {
            where.append(" AND ").append(condition);
            arguments.add(value instanceof Instant instant ? timestamp(instant) : value);
        }
    }

    private AuditRecord mapRecord(ResultSet rs, int rowNum) throws SQLException {
        return new AuditRecord(
                rs.getObject("id", UUID.class),
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("chain_scope"),
                rs.getLong("seq_no"),
                rs.getString("actor"),
                roles(rs.getString("roles")),
                rs.getString("action"),
                rs.getString("resource"),
                rs.getString("before_state"),
                rs.getString("after_state"),
                rs.getString("decision"),
                rs.getString("reason"),
                rs.getString("request_id"),
                rs.getString("user_agent"),
                rs.getString("session_id"),
                AuditFieldChanges.decode(rs.getString("changed_fields")),
                rs.getTimestamp("occurred_at").toInstant(),
                rs.getString("prev_hash"),
                rs.getString("hash"));
    }

    private AuditChainAnchor mapAnchor(ResultSet rs, int rowNum) throws SQLException {
        return new AuditChainAnchor(
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("chain_scope"),
                rs.getObject("head_seq_no", Long.class),
                rs.getString("head_hash"),
                rs.getLong("expected_length"),
                rs.getObject("tail_seq_no", Long.class),
                rs.getString("tail_hash"));
    }

    private static String roles(Set<Role> roles) {
        if (roles == null || roles.isEmpty()) {
            return "";
        }
        return roles.stream()
                .map(Enum::name)
                .sorted(Comparator.naturalOrder())
                .collect(Collectors.joining(","));
    }

    private static Set<Role> roles(String value) {
        if (value == null || value.isBlank()) {
            return Set.of();
        }
        return Arrays.stream(value.split(",")).map(Role::valueOf).collect(Collectors.toUnmodifiableSet());
    }

    private static Timestamp timestamp(Instant value) {
        return value == null ? null : Timestamp.from(value);
    }

    private static String scopeOf(UUID regionId) {
        return regionId == null ? "center" : "region:" + regionId;
    }
}
