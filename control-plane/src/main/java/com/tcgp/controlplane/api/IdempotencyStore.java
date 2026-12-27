package com.tcgp.controlplane.api;

import java.time.Instant;
import java.util.Optional;

/**
 * 幂等结果持久化抽象（G2-25）：跨控制面多副本/重启重放首次写请求结果。
 * 所有查询与写入必须携带租户/区域/用户数据域，禁止跨租户共享。
 */
public interface IdempotencyStore {

    Optional<StoredResponse> find(Key key);

    void save(Key key, StoredResponse response);

    void delete(Key key);

    record Key(
            String tenantId,
            String regionId,
            String userId,
            String method,
            String path,
            String idempotencyKey) {}

    record StoredResponse(
            String fingerprint, int status, String contentType, byte[] body, Instant expiresAt) {}
}
