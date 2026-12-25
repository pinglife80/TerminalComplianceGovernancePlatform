package com.tcgp.controlplane.node;

import java.time.Instant;
import java.util.UUID;

/** 注册令牌签发响应：明文令牌仅本次返回，服务端只保存哈希。 */
public record NodeRegistrationTokenView(
        UUID tokenId,
        UUID tenantId,
        UUID regionId,
        String token,
        String note,
        Instant createdAt,
        Instant expiresAt) {}
