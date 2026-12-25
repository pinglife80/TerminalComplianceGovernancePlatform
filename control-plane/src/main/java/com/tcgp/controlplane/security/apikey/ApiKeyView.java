package com.tcgp.controlplane.security.apikey;

import com.tcgp.controlplane.security.Role;
import java.time.Instant;
import java.util.Comparator;
import java.util.List;
import java.util.UUID;

/** API Key 安全视图：不包含明文密钥与哈希。 */
public record ApiKeyView(
        UUID apiKeyId,
        UUID tenantId,
        UUID regionId,
        String name,
        String keyPrefix,
        List<String> roles,
        String status,
        Instant expiresAt,
        Instant revokedAt,
        String revokedBy,
        String revokeReason,
        UUID rotatedFrom,
        String createdBy,
        Instant createdAt,
        Instant lastUsedAt) {

    public static ApiKeyView from(ApiKeyRecord record, Instant now) {
        String status;
        if (record.revoked()) {
            status = "REVOKED";
        } else if (record.expiredAt(now)) {
            status = "EXPIRED";
        } else {
            status = "ACTIVE";
        }
        List<String> roles = record.roles().stream()
                .map(Role::name)
                .sorted(Comparator.naturalOrder())
                .toList();
        return new ApiKeyView(
                record.apiKeyId(),
                record.tenantId(),
                record.regionId(),
                record.name(),
                record.keyPrefix(),
                roles,
                status,
                record.expiresAt(),
                record.revokedAt(),
                record.revokedBy(),
                record.revokeReason(),
                record.rotatedFrom(),
                record.createdBy(),
                record.createdAt(),
                record.lastUsedAt());
    }
}
