package com.tcgp.controlplane.api;

import java.sql.Timestamp;
import java.time.Instant;
import java.util.Optional;
import java.util.function.Supplier;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.context.annotation.Profile;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Component;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.TransactionDefinition;
import org.springframework.transaction.support.TransactionTemplate;

/** 控制面 PostgreSQL 幂等结果仓储（V24 api_idempotency，RLS 按租户/区域隔离，G2-25 / STD-DB-001）。 */
@Component
@Profile("!in-memory & !demo")
public class PostgresIdempotencyStore implements IdempotencyStore {

    private final JdbcTemplate jdbc;
    private final TransactionTemplate transactions;
    private final TransactionTemplate readOnlyTransactions;

    public PostgresIdempotencyStore(
            JdbcTemplate jdbc, ObjectProvider<PlatformTransactionManager> transactionManagerProvider) {
        this.jdbc = jdbc;
        PlatformTransactionManager manager = transactionManagerProvider.getIfAvailable();
        this.transactions = manager == null ? null : new TransactionTemplate(manager);
        this.readOnlyTransactions = manager == null ? null : readOnlyTransactions(manager);
    }

    private static TransactionTemplate readOnlyTransactions(PlatformTransactionManager manager) {
        TransactionTemplate template = new TransactionTemplate(manager);
        template.setPropagationBehavior(TransactionDefinition.PROPAGATION_REQUIRES_NEW);
        template.setReadOnly(true);
        return template;
    }

    @Override
    public Optional<StoredResponse> find(Key key) {
        return inTransaction(key, true, () -> jdbc.query(
                        """
                        SELECT fingerprint, status, content_type, body, expires_at
                        FROM api_idempotency
                        WHERE tenant_id = ?::uuid AND region_id = ?::uuid AND user_id = ?
                          AND method = ? AND path = ? AND idem_key = ?
                        """,
                        (rs, rowNum) -> new StoredResponse(
                                rs.getString("fingerprint"),
                                rs.getInt("status"),
                                rs.getString("content_type"),
                                rs.getBytes("body"),
                                rs.getTimestamp("expires_at").toInstant()),
                        key.tenantId(),
                        key.regionId(),
                        key.userId(),
                        key.method(),
                        key.path(),
                        key.idempotencyKey())
                .stream()
                .findFirst());
    }

    @Override
    public void save(Key key, StoredResponse response) {
        inTransaction(key, false, () -> {
            jdbc.update(
                    """
                    INSERT INTO api_idempotency
                        (tenant_id, region_id, user_id, method, path, idem_key, fingerprint,
                         status, content_type, body, expires_at, created_at)
                    VALUES (?::uuid, ?::uuid, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                    ON CONFLICT (tenant_id, region_id, user_id, method, path, idem_key) DO UPDATE SET
                        fingerprint = EXCLUDED.fingerprint,
                        status = EXCLUDED.status,
                        content_type = EXCLUDED.content_type,
                        body = EXCLUDED.body,
                        expires_at = EXCLUDED.expires_at,
                        created_at = EXCLUDED.created_at
                    """,
                    key.tenantId(),
                    key.regionId(),
                    key.userId(),
                    key.method(),
                    key.path(),
                    key.idempotencyKey(),
                    response.fingerprint(),
                    response.status(),
                    response.contentType(),
                    response.body(),
                    Timestamp.from(response.expiresAt()),
                    Timestamp.from(Instant.now()));
            return null;
        });
    }

    @Override
    public void delete(Key key) {
        inTransaction(key, false, () -> jdbc.update(
                """
                DELETE FROM api_idempotency
                WHERE tenant_id = ?::uuid AND region_id = ?::uuid AND user_id = ?
                  AND method = ? AND path = ? AND idem_key = ?
                """,
                key.tenantId(),
                key.regionId(),
                key.userId(),
                key.method(),
                key.path(),
                key.idempotencyKey()));
    }

    @Override
    public ClaimOutcome claim(Key key, String fingerprint, Instant now, Instant leaseUntil) {
        return inTransaction(key, false, () -> {
            boolean acquired = !jdbc.query(
                            """
                            INSERT INTO api_idempotency_claim
                                (tenant_id, region_id, user_id, method, path, idem_key,
                                 fingerprint, lease_until, created_at)
                            VALUES (?::uuid, ?::uuid, ?, ?, ?, ?, ?, ?, ?)
                            ON CONFLICT (tenant_id, region_id, user_id, method, path, idem_key)
                            DO UPDATE SET
                                fingerprint = EXCLUDED.fingerprint,
                                lease_until = EXCLUDED.lease_until,
                                created_at = EXCLUDED.created_at
                            WHERE api_idempotency_claim.lease_until <= ?::timestamptz
                            RETURNING 1
                            """,
                            (rs, rowNum) -> 1,
                            key.tenantId(),
                            key.regionId(),
                            key.userId(),
                            key.method(),
                            key.path(),
                            key.idempotencyKey(),
                            fingerprint,
                            Timestamp.from(leaseUntil),
                            Timestamp.from(now),
                            Timestamp.from(now))
                    .isEmpty();
            if (acquired) {
                return ClaimOutcome.ACQUIRED;
            }
            String existing = jdbc.query(
                            """
                            SELECT fingerprint
                            FROM api_idempotency_claim
                            WHERE tenant_id = ?::uuid AND region_id = ?::uuid AND user_id = ?
                              AND method = ? AND path = ? AND idem_key = ?
                            """,
                            (rs, rowNum) -> rs.getString("fingerprint"),
                            key.tenantId(),
                            key.regionId(),
                            key.userId(),
                            key.method(),
                            key.path(),
                            key.idempotencyKey())
                    .stream()
                    .findFirst()
                    .orElse(null);
            if (existing != null && !existing.equals(fingerprint)) {
                return ClaimOutcome.CONFLICT;
            }
            return ClaimOutcome.BUSY;
        });
    }

    @Override
    public void release(Key key, String fingerprint) {
        inTransaction(key, false, () -> jdbc.update(
                """
                DELETE FROM api_idempotency_claim
                WHERE tenant_id = ?::uuid AND region_id = ?::uuid AND user_id = ?
                  AND method = ? AND path = ? AND idem_key = ? AND fingerprint = ?
                """,
                key.tenantId(),
                key.regionId(),
                key.userId(),
                key.method(),
                key.path(),
                key.idempotencyKey(),
                fingerprint));
    }

    private <T> T inTransaction(Key key, boolean readOnly, Supplier<T> work) {
        if (transactions == null) {
            throw new IllegalStateException("PostgresIdempotencyStore requires a transaction manager");
        }
        TransactionTemplate template = readOnly ? readOnlyTransactions : transactions;
        return template.execute(status -> {
            jdbc.queryForObject(
                    """
                    SELECT set_config('app.tenant_id', ?, true)
                        || set_config('app.region_id', ?, true)
                    """,
                    String.class,
                    key.tenantId(),
                    key.regionId());
            return work.get();
        });
    }
}
