package com.tcgp.controlplane.security.apikey;

import com.tcgp.controlplane.security.Role;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.Arrays;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import java.util.stream.Collectors;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Component;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.support.TransactionTemplate;

/** 控制面 PostgreSQL API Key 仓储（V7 迁移，哈希存储、租户/区域隔离、轮换原子）。 */
@Component
@ConditionalOnProperty(
        name = "tcgp.auth.api-key.store",
        havingValue = "postgres",
        matchIfMissing = true)
public class PostgresApiKeyStore implements ApiKeyStore {

    private static final String COLUMNS = """
            api_key_id, tenant_id, region_id, name, key_prefix, key_hash, roles, expires_at,
            revoked_at, revoked_by, revoke_reason, rotated_from, created_by, created_at, last_used_at
            """;

    private final JdbcTemplate jdbc;
    private final TransactionTemplate transactions;

    public PostgresApiKeyStore(JdbcTemplate jdbc, PlatformTransactionManager transactionManager) {
        this.jdbc = jdbc;
        this.transactions = new TransactionTemplate(transactionManager);
    }

    @Override
    public ApiKeyRecord insert(ApiKeyRecord record) {
        jdbc.update(
                """
                INSERT INTO api_key (
                    api_key_id, tenant_id, region_id, name, key_prefix, key_hash, roles, expires_at,
                    revoked_at, revoked_by, revoke_reason, rotated_from, created_by, created_at,
                    last_used_at)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                """,
                record.apiKeyId(),
                record.tenantId(),
                record.regionId(),
                record.name(),
                record.keyPrefix(),
                record.keyHash(),
                encodeRoles(record.roles()),
                Timestamp.from(record.expiresAt()),
                timestampOf(record.revokedAt()),
                record.revokedBy(),
                record.revokeReason(),
                record.rotatedFrom(),
                record.createdBy(),
                Timestamp.from(record.createdAt()),
                timestampOf(record.lastUsedAt()));
        return record;
    }

    @Override
    public Optional<ApiKeyRecord> findByHash(String keyHash) {
        List<ApiKeyRecord> result = jdbc.query(
                "SELECT " + COLUMNS + " FROM api_key WHERE key_hash = ?",
                mapper(),
                keyHash);
        return result.stream().findFirst();
    }

    @Override
    public Optional<ApiKeyRecord> findById(UUID tenantId, UUID regionId, UUID apiKeyId) {
        List<ApiKeyRecord> result = jdbc.query(
                "SELECT " + COLUMNS + " FROM api_key"
                        + " WHERE tenant_id = ? AND region_id = ? AND api_key_id = ?",
                mapper(),
                tenantId,
                regionId,
                apiKeyId);
        return result.stream().findFirst();
    }

    @Override
    public List<ApiKeyRecord> list(UUID tenantId, UUID regionId) {
        return jdbc.query(
                "SELECT " + COLUMNS + " FROM api_key"
                        + " WHERE tenant_id = ? AND region_id = ? ORDER BY created_at DESC",
                mapper(),
                tenantId,
                regionId);
    }

    @Override
    public boolean revoke(
            UUID tenantId,
            UUID regionId,
            UUID apiKeyId,
            Instant revokedAt,
            String revokedBy,
            String reason) {
        int updated = jdbc.update(
                """
                UPDATE api_key
                SET revoked_at = ?, revoked_by = ?, revoke_reason = ?
                WHERE tenant_id = ? AND region_id = ? AND api_key_id = ? AND revoked_at IS NULL
                """,
                Timestamp.from(revokedAt),
                revokedBy,
                reason,
                tenantId,
                regionId,
                apiKeyId);
        return updated > 0;
    }

    @Override
    public ApiKeyRecord rotate(
            UUID tenantId,
            UUID regionId,
            UUID apiKeyId,
            ApiKeyRecord replacement,
            Instant revokedAt,
            String revokedBy,
            String reason) {
        ApiKeyRecord result = transactions.execute(status -> {
            List<ApiKeyRecord> existing = jdbc.query(
                    "SELECT " + COLUMNS + " FROM api_key"
                            + " WHERE tenant_id = ? AND region_id = ? AND api_key_id = ?"
                            + " FOR UPDATE",
                    mapper(),
                    tenantId,
                    regionId,
                    apiKeyId);
            if (existing.isEmpty()) {
                throw new ApiKeyNotFoundException("API Key 不存在");
            }
            ApiKeyRecord current = existing.get(0);
            if (!current.activeAt(revokedAt)) {
                throw new ApiKeyConflictException("仅 ACTIVE API Key 可轮换");
            }
            int updated = jdbc.update(
                    """
                    UPDATE api_key
                    SET revoked_at = ?, revoked_by = ?, revoke_reason = ?
                    WHERE tenant_id = ? AND region_id = ? AND api_key_id = ?
                    """,
                    Timestamp.from(revokedAt),
                    revokedBy,
                    reason,
                    tenantId,
                    regionId,
                    apiKeyId);
            if (updated != 1) {
                throw new ApiKeyConflictException("API Key 状态已变化，请重试");
            }
            insert(replacement);
            return replacement;
        });
        return result;
    }

    @Override
    public void touchLastUsed(UUID tenantId, UUID regionId, UUID apiKeyId, Instant usedAt) {
        jdbc.update(
                "UPDATE api_key SET last_used_at = ?"
                        + " WHERE tenant_id = ? AND region_id = ? AND api_key_id = ?",
                Timestamp.from(usedAt),
                tenantId,
                regionId,
                apiKeyId);
    }

    private static RowMapper<ApiKeyRecord> mapper() {
        return (ResultSet rs, int rowNum) -> mapRow(rs);
    }

    private static ApiKeyRecord mapRow(ResultSet rs) throws SQLException {
        return new ApiKeyRecord(
                rs.getObject("api_key_id", UUID.class),
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("name"),
                rs.getString("key_prefix"),
                rs.getString("key_hash"),
                decodeRoles(rs.getString("roles")),
                rs.getTimestamp("expires_at").toInstant(),
                instantOf(rs.getTimestamp("revoked_at")),
                rs.getString("revoked_by"),
                rs.getString("revoke_reason"),
                rs.getObject("rotated_from", UUID.class),
                rs.getString("created_by"),
                rs.getTimestamp("created_at").toInstant(),
                instantOf(rs.getTimestamp("last_used_at")));
    }

    private static String encodeRoles(Set<Role> roles) {
        return roles.stream()
                .map(Role::name)
                .sorted()
                .collect(Collectors.joining(","));
    }

    private static Set<Role> decodeRoles(String raw) {
        if (raw == null || raw.isBlank()) {
            return Set.of();
        }
        Set<Role> roles = Arrays.stream(raw.split(","))
                .map(String::trim)
                .filter(item -> !item.isEmpty())
                .map(Role::from)
                .flatMap(Optional::stream)
                .collect(Collectors.toCollection(LinkedHashSet::new));
        return Set.copyOf(roles);
    }

    private static Timestamp timestampOf(Instant instant) {
        return instant == null ? null : Timestamp.from(instant);
    }

    private static Instant instantOf(Timestamp timestamp) {
        return timestamp == null ? null : timestamp.toInstant();
    }
}
