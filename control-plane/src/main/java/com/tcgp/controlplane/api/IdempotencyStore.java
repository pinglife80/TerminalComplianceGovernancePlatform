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

    /**
     * 尝试获取同一幂等键的首次执行短租约，实现跨副本并发互斥（G2-25）。
     * 默认实现允许执行，便于内存/测试实现保持既有语义。
     */
    default ClaimOutcome claim(Key key, String fingerprint, Instant now, Instant leaseUntil) {
        return ClaimOutcome.ACQUIRED;
    }

    /** 释放本次请求持有的 claim；仅释放同指纹的 claim，避免误删其他副本的新租约。 */
    default void release(Key key, String fingerprint) {
        // 默认无跨副本租约。
    }

    enum ClaimOutcome {
        ACQUIRED,
        BUSY,
        CONFLICT
    }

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
