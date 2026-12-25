package com.tcgp.controlplane.security.apikey;

import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;

/** API Key 仓储抽象：PostgreSQL 为生产实现，内存实现仅用于本地 demo/测试。 */
public interface ApiKeyStore {

    ApiKeyRecord insert(ApiKeyRecord record);

    Optional<ApiKeyRecord> findByHash(String keyHash);

    Optional<ApiKeyRecord> findById(UUID tenantId, UUID regionId, UUID apiKeyId);

    List<ApiKeyRecord> list(UUID tenantId, UUID regionId);

    /**
     * 撤销仍有效的 API Key；不存在返回 false。
     *
     * @return true 表示本次状态发生变更，false 表示不存在或已吊销
     */
    boolean revoke(
            UUID tenantId,
            UUID regionId,
            UUID apiKeyId,
            Instant revokedAt,
            String revokedBy,
            String reason);

    /**
     * 原子轮换：插入新密钥并吊销旧密钥（旧密钥已吊销/过期时抛出冲突）。
     */
    ApiKeyRecord rotate(
            UUID tenantId,
            UUID regionId,
            UUID apiKeyId,
            ApiKeyRecord replacement,
            Instant revokedAt,
            String revokedBy,
            String reason);

    void touchLastUsed(UUID tenantId, UUID regionId, UUID apiKeyId, Instant usedAt);
}
