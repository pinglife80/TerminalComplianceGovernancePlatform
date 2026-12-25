package com.tcgp.controlplane.audit;

import com.tcgp.controlplane.security.Role;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Duration;
import java.time.Instant;
import java.util.Arrays;
import java.util.Comparator;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import java.util.stream.Collectors;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Component;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.support.TransactionTemplate;

/** PostgreSQL 持久待写队列；SKIP LOCKED 与租约支持多副本调度恢复。 */
@Component("auditRetryStore")
@ConditionalOnProperty(name = "tcgp.audit.store", havingValue = "postgres", matchIfMissing = true)
public class PostgresAuditRetryStore implements AuditRetryStore {

    private static final long QUEUE_LOCK = 7_261_947_381_927_465L;

    private final JdbcTemplate jdbc;
    private final TransactionTemplate transactions;

    public PostgresAuditRetryStore(JdbcTemplate jdbc, PlatformTransactionManager transactionManager) {
        this.jdbc = jdbc;
        this.transactions = new TransactionTemplate(transactionManager);
    }

    @Override
    public boolean enqueue(UUID eventId, AuditEvent event, Instant nextAttemptAt, int maxPending) {
        return Boolean.TRUE.equals(transactions.execute(ignored -> {
            jdbc.queryForObject("SELECT pg_advisory_xact_lock(?)", String.class, QUEUE_LOCK);
            if (jdbc.queryForObject(
                    "SELECT count(*) FROM audit_pending_event WHERE event_id = ?",
                    Long.class,
                    eventId) > 0) {
                return true;
            }
            Long count = jdbc.queryForObject(
                    "SELECT count(*) FROM audit_pending_event WHERE status = 'PENDING'", Long.class);
            if (count != null && count >= maxPending) {
                return false;
            }
            jdbc.update(
                    """
                    INSERT INTO audit_pending_event (
                        event_id, tenant_id, region_id, chain_scope, actor, roles, action, resource,
                        before_state, after_state, decision, reason, request_id, user_agent,
                        session_id, changed_fields, occurred_at, next_attempt_at)
                    VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                    """,
                    eventId,
                    event.tenantId(),
                    event.regionId(),
                    event.chainScope(),
                    event.actor(),
                    roles(event.roles()),
                    event.action(),
                    event.resource(),
                    event.beforeState(),
                    event.afterState(),
                    event.decision(),
                    event.reason(),
                    event.requestId(),
                    event.userAgent(),
                    event.sessionId(),
                    AuditFieldChanges.encode(event.changedFields()),
                    timestamp(event.at()),
                    timestamp(nextAttemptAt));
            return true;
        }));
    }

    @Override
    public int pendingCount() {
        Long count = jdbc.queryForObject(
                "SELECT count(*) FROM audit_pending_event WHERE status = 'PENDING'", Long.class);
        return count == null ? 0 : count.intValue();
    }

    @Override
    public List<PendingAuditEvent> claimDue(
            Instant now, int batchSize, Duration lease, String owner) {
        return jdbc.query(
                """
                WITH due AS (
                    SELECT event_id
                    FROM audit_pending_event
                    WHERE status = 'PENDING'
                      AND next_attempt_at <= ?
                      AND (lease_until IS NULL OR lease_until <= ?)
                    ORDER BY next_attempt_at, event_id
                    FOR UPDATE SKIP LOCKED
                    LIMIT ?
                )
                UPDATE audit_pending_event AS pending
                SET lease_owner = ?, lease_until = ?, updated_at = now()
                FROM due
                WHERE pending.event_id = due.event_id
                RETURNING pending.event_id, pending.tenant_id, pending.region_id, pending.chain_scope,
                          pending.actor, pending.roles, pending.action, pending.resource,
                          pending.before_state, pending.after_state, pending.decision, pending.reason,
                          pending.request_id, pending.user_agent, pending.session_id,
                          pending.changed_fields, pending.occurred_at, pending.attempts
                """,
                (rs, rowNum) -> new PendingAuditEvent(
                        rs.getObject("event_id", UUID.class), mapEvent(rs), rs.getInt("attempts")),
                timestamp(now),
                timestamp(now),
                batchSize,
                owner,
                timestamp(now.plus(lease)));
    }

    @Override
    public void complete(UUID eventId) {
        jdbc.update("DELETE FROM audit_pending_event WHERE event_id = ?", eventId);
    }

    @Override
    public void reschedule(UUID eventId, int attempts, Instant nextAttemptAt, String failureType) {
        jdbc.update(
                """
                UPDATE audit_pending_event
                SET attempts = ?, next_attempt_at = ?, last_error = ?,
                    lease_owner = NULL, lease_until = NULL, updated_at = now()
                WHERE event_id = ? AND status = 'PENDING'
                """,
                attempts,
                timestamp(nextAttemptAt),
                failureType,
                eventId);
    }

    @Override
    public void markDeadLetter(UUID eventId, String failureType) {
        jdbc.update(
                """
                UPDATE audit_pending_event
                SET status = 'DEAD_LETTER', last_error = ?,
                    lease_owner = NULL, lease_until = NULL, updated_at = now()
                WHERE event_id = ?
                """,
                failureType,
                eventId);
    }

    private static AuditEvent mapEvent(ResultSet rs) throws SQLException {
        Timestamp occurredAt = rs.getTimestamp("occurred_at");
        return new AuditEvent(
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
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
                occurredAt == null ? null : occurredAt.toInstant());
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
}
