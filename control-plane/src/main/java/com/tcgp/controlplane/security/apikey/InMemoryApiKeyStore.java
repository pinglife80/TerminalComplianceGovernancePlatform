package com.tcgp.controlplane.security.apikey;

import com.tcgp.controlplane.security.Role;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** API Key 内存仓储：仅用于本地 demo/测试；生产使用 {@link PostgresApiKeyStore}。 */
@Component
@ConditionalOnProperty(name = "tcgp.auth.api-key.store", havingValue = "memory")
public class InMemoryApiKeyStore implements ApiKeyStore {

    private final Map<UUID, ApiKeyRecord> records = new LinkedHashMap<>();

    @Override
    public synchronized ApiKeyRecord insert(ApiKeyRecord record) {
        records.put(record.apiKeyId(), record);
        return record;
    }

    @Override
    public synchronized Optional<ApiKeyRecord> findByHash(String keyHash) {
        return records.values().stream()
                .filter(record -> record.keyHash().equals(keyHash))
                .findFirst();
    }

    @Override
    public synchronized Optional<ApiKeyRecord> findById(
            UUID tenantId, UUID regionId, UUID apiKeyId) {
        ApiKeyRecord record = records.get(apiKeyId);
        if (record == null
                || !record.tenantId().equals(tenantId)
                || !record.regionId().equals(regionId)) {
            return Optional.empty();
        }
        return Optional.of(record);
    }

    @Override
    public synchronized List<ApiKeyRecord> list(UUID tenantId, UUID regionId) {
        List<ApiKeyRecord> result = new ArrayList<>();
        for (ApiKeyRecord record : records.values()) {
            if (record.tenantId().equals(tenantId) && record.regionId().equals(regionId)) {
                result.add(record);
            }
        }
        result.sort(Comparator.comparing(ApiKeyRecord::createdAt).reversed());
        return result;
    }

    @Override
    public synchronized boolean revoke(
            UUID tenantId,
            UUID regionId,
            UUID apiKeyId,
            Instant revokedAt,
            String revokedBy,
            String reason) {
        ApiKeyRecord existing = records.get(apiKeyId);
        if (existing == null
                || !existing.tenantId().equals(tenantId)
                || !existing.regionId().equals(regionId)
                || existing.revoked()) {
            return false;
        }
        records.put(apiKeyId, revoked(existing, revokedAt, revokedBy, reason));
        return true;
    }

    @Override
    public synchronized ApiKeyRecord rotate(
            UUID tenantId,
            UUID regionId,
            UUID apiKeyId,
            ApiKeyRecord replacement,
            Instant revokedAt,
            String revokedBy,
            String reason) {
        ApiKeyRecord existing = records.get(apiKeyId);
        if (existing == null
                || !existing.tenantId().equals(tenantId)
                || !existing.regionId().equals(regionId)) {
            throw new ApiKeyNotFoundException("API Key 不存在");
        }
        if (!existing.activeAt(revokedAt)) {
            throw new ApiKeyConflictException("仅 ACTIVE API Key 可轮换");
        }
        records.put(apiKeyId, revoked(existing, revokedAt, revokedBy, reason));
        records.put(replacement.apiKeyId(), replacement);
        return replacement;
    }

    @Override
    public synchronized void touchLastUsed(
            UUID tenantId, UUID regionId, UUID apiKeyId, Instant usedAt) {
        ApiKeyRecord existing = records.get(apiKeyId);
        if (existing != null
                && existing.tenantId().equals(tenantId)
                && existing.regionId().equals(regionId)) {
            records.put(apiKeyId, existing.withLastUsedAt(usedAt));
        }
    }

    private static ApiKeyRecord revoked(
            ApiKeyRecord record, Instant revokedAt, String revokedBy, String reason) {
        return new ApiKeyRecord(
                record.apiKeyId(),
                record.tenantId(),
                record.regionId(),
                record.name(),
                record.keyPrefix(),
                record.keyHash(),
                record.roles(),
                record.expiresAt(),
                revokedAt,
                revokedBy,
                reason,
                record.rotatedFrom(),
                record.createdBy(),
                record.createdAt(),
                record.lastUsedAt());
    }

    static String encodeRoles(java.util.Set<Role> roles) {
        return roles.stream()
                .map(Role::name)
                .sorted()
                .reduce((left, right) -> left + "," + right)
                .orElse("");
    }
}
