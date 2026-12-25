package com.tcgp.controlplane.security.apikey;

import com.tcgp.controlplane.security.Role;
import java.time.Instant;
import java.util.Set;
import java.util.UUID;

/** API Key 持久化记录（含不可逆哈希，禁止直接返回给客户端或写入日志/审计）。 */
public record ApiKeyRecord(
        UUID apiKeyId,
        UUID tenantId,
        UUID regionId,
        String name,
        String keyPrefix,
        String keyHash,
        Set<Role> roles,
        Instant expiresAt,
        Instant revokedAt,
        String revokedBy,
        String revokeReason,
        UUID rotatedFrom,
        String createdBy,
        Instant createdAt,
        Instant lastUsedAt) {

    public ApiKeyRecord {
        roles = roles == null ? Set.of() : Set.copyOf(roles);
    }

    public boolean revoked() {
        return revokedAt != null;
    }

    public boolean expiredAt(Instant now) {
        return !expiresAt.isAfter(now);
    }

    public boolean activeAt(Instant now) {
        return !revoked() && !expiredAt(now);
    }

    public ApiKeyRecord withLastUsedAt(Instant usedAt) {
        return new ApiKeyRecord(
                apiKeyId,
                tenantId,
                regionId,
                name,
                keyPrefix,
                keyHash,
                roles,
                expiresAt,
                revokedAt,
                revokedBy,
                revokeReason,
                rotatedFrom,
                createdBy,
                createdAt,
                usedAt);
    }
}
