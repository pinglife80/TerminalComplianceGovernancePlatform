package com.tcgp.controlplane.security.apikey;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.security.SecureRandom;
import java.time.Clock;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Base64;
import java.util.Comparator;
import java.util.HexFormat;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Service;

/**
 * 机器身份 API Key 服务（FR-GOV-03、系统设计 §5.11/§6.1/§8.2/§8.4）：
 * 随机生成高熵密钥、仅存储 SHA-256 哈希、按租户/区域与角色 scope 绑定、180 天强制轮换、
 * 支持轮换与吊销；明文只在创建/轮换响应返回一次，不写日志与审计。
 */
@Service
public class ApiKeyService {

    private static final Logger LOGGER = LoggerFactory.getLogger(ApiKeyService.class);
    private static final String TOKEN_PREFIX = "tcgp_ak_";
    private static final int TOKEN_BYTES = 32;
    private static final int DISPLAY_PREFIX_LENGTH = 16;
    private static final int MAX_RAW_KEY_LENGTH = 256;
    private static final int MAX_NAME_LENGTH = 128;
    private static final int MAX_REASON_LENGTH = 256;

    private final ApiKeyStore store;
    private final ApiKeyProperties properties;
    private final AuditSink auditSink;
    private final Clock clock;
    private final SecureRandom secureRandom = new SecureRandom();

    public ApiKeyService(
            ApiKeyStore store,
            ApiKeyProperties properties,
            AuditSink auditSink,
            Clock clock) {
        this.store = store;
        this.properties = properties;
        this.auditSink = auditSink;
        this.clock = clock;
    }

    public List<ApiKeyView> list(TenantContext context) {
        Instant now = clock.instant();
        List<ApiKeyRecord> records = new ArrayList<>(
                store.list(context.tenantId(), context.regionId()));
        records.sort(Comparator.comparing(ApiKeyRecord::createdAt)
                .reversed()
                .thenComparing(record -> record.apiKeyId().toString()));
        return records.stream().map(record -> ApiKeyView.from(record, now)).toList();
    }

    public ApiKeyIssued create(TenantContext context, ApiKeyCreateRequest request) {
        String name = validateName(request == null ? null : request.name());
        Set<Role> roles = validateRoles(request == null ? null : request.roles());
        Instant now = clock.instant();
        IssuedToken token = generateToken();
        ApiKeyRecord record = new ApiKeyRecord(
                UUID.randomUUID(),
                context.tenantId(),
                context.regionId(),
                name,
                token.prefix(),
                token.hash(),
                roles,
                now.plus(properties.effectiveTtl()),
                null,
                null,
                null,
                null,
                context.userId(),
                now,
                null);
        store.insert(record);
        audit(context, "auth.api_key.create", record, "created");
        return new ApiKeyIssued(ApiKeyView.from(record, now), token.raw());
    }

    public ApiKeyIssued rotate(
            TenantContext context, String apiKeyId, ApiKeyReasonRequest request) {
        UUID id = parseId(apiKeyId);
        String reason = validateReason(request == null ? null : request.reason(), "ROTATED");
        ApiKeyRecord existing = store
                .findById(context.tenantId(), context.regionId(), id)
                .orElseThrow(() -> new ApiKeyNotFoundException("API Key 不存在"));
        Instant now = clock.instant();
        if (!existing.activeAt(now)) {
            throw new ApiKeyConflictException("仅 ACTIVE API Key 可轮换");
        }
        IssuedToken token = generateToken();
        ApiKeyRecord replacement = new ApiKeyRecord(
                UUID.randomUUID(),
                existing.tenantId(),
                existing.regionId(),
                existing.name(),
                token.prefix(),
                token.hash(),
                existing.roles(),
                now.plus(properties.effectiveTtl()),
                null,
                null,
                null,
                existing.apiKeyId(),
                context.userId(),
                now,
                null);
        ApiKeyRecord saved = store.rotate(
                context.tenantId(),
                context.regionId(),
                existing.apiKeyId(),
                replacement,
                now,
                context.userId(),
                reason);
        audit(context, "auth.api_key.rotate", saved, "rotated_from=" + existing.apiKeyId());
        return new ApiKeyIssued(ApiKeyView.from(saved, now), token.raw());
    }

    public ApiKeyView revoke(
            TenantContext context, String apiKeyId, ApiKeyReasonRequest request) {
        UUID id = parseId(apiKeyId);
        String reason = validateReason(request == null ? null : request.reason(), "REVOKED");
        ApiKeyRecord existing = store
                .findById(context.tenantId(), context.regionId(), id)
                .orElseThrow(() -> new ApiKeyNotFoundException("API Key 不存在"));
        Instant now = clock.instant();
        if (existing.revoked()) {
            return ApiKeyView.from(existing, now);
        }
        boolean changed = store.revoke(
                context.tenantId(),
                context.regionId(),
                id,
                now,
                context.userId(),
                reason);
        ApiKeyRecord updated = store
                .findById(context.tenantId(), context.regionId(), id)
                .orElseThrow(() -> new ApiKeyNotFoundException("API Key 不存在"));
        if (changed) {
            audit(context, "auth.api_key.revoke", updated, "revoked");
        }
        return ApiKeyView.from(updated, now);
    }

    /**
     * 按明文密钥查找记录（含已吊销/过期记录，由调用方统一拒绝并脱敏处理）。
     */
    public Optional<ApiKeyRecord> lookup(String rawKey) {
        if (!properties.isEnabled()
                || rawKey == null
                || rawKey.isBlank()
                || rawKey.length() > MAX_RAW_KEY_LENGTH
                || !rawKey.startsWith(TOKEN_PREFIX)) {
            return Optional.empty();
        }
        return store.findByHash(hash(rawKey));
    }

    public boolean activeAt(ApiKeyRecord record, Instant now) {
        return record.activeAt(now);
    }

    public void touchLastUsed(ApiKeyRecord record, Instant usedAt) {
        try {
            store.touchLastUsed(
                    record.tenantId(), record.regionId(), record.apiKeyId(), usedAt);
        } catch (RuntimeException ex) {
            LOGGER.warn("update api key last_used_at failed: {}", ex.getClass().getSimpleName());
        }
    }

    private IssuedToken generateToken() {
        byte[] random = new byte[TOKEN_BYTES];
        secureRandom.nextBytes(random);
        String raw = TOKEN_PREFIX + Base64.getUrlEncoder().withoutPadding().encodeToString(random);
        String prefix = raw.substring(0, Math.min(DISPLAY_PREFIX_LENGTH, raw.length()));
        return new IssuedToken(raw, prefix, hash(raw));
    }

    static String hash(String raw) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            return HexFormat.of().formatHex(digest.digest(raw.getBytes(StandardCharsets.UTF_8)));
        } catch (NoSuchAlgorithmException ex) {
            throw new IllegalStateException("SHA-256 unavailable", ex);
        }
    }

    private void audit(TenantContext context, String action, ApiKeyRecord record, String reason) {
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                "auth:api_key:" + record.apiKeyId(),
                null,
                "name=" + record.name()
                        + ";prefix=" + record.keyPrefix()
                        + ";roles=" + InMemoryApiKeyStore.encodeRoles(record.roles())
                        + ";expiresAt=" + record.expiresAt()
                        + ";rotatedFrom="
                        + (record.rotatedFrom() == null ? "" : record.rotatedFrom()),
                "ALLOW",
                reason,
                context.requestId(),
                context.userAgent(),
                clock.instant()));
    }

    private static UUID parseId(String raw) {
        if (raw == null || raw.isBlank() || raw.length() > 64) {
            throw new IllegalArgumentException("apiKeyId 必须为 UUID");
        }
        try {
            return UUID.fromString(raw.trim());
        } catch (IllegalArgumentException ex) {
            throw new IllegalArgumentException("apiKeyId 必须为 UUID");
        }
    }

    private static String validateName(String raw) {
        if (raw == null) {
            throw new IllegalArgumentException("name 必填");
        }
        String name = raw.trim();
        if (name.isEmpty() || name.length() > MAX_NAME_LENGTH || hasControlChars(name)) {
            throw new IllegalArgumentException("name 长度需为 1-128 且不得包含控制字符");
        }
        return name;
    }

    private static Set<Role> validateRoles(List<String> raw) {
        if (raw == null || raw.isEmpty()) {
            throw new IllegalArgumentException("roles 至少包含一个有效角色");
        }
        Set<Role> roles = new LinkedHashSet<>();
        for (String item : raw) {
            if (item == null) {
                throw new IllegalArgumentException("roles 含空角色");
            }
            Role role = Role.from(item).orElseThrow(
                    () -> new IllegalArgumentException("roles 含未知角色: " + item));
            roles.add(role);
        }
        return Set.copyOf(roles);
    }

    private static String validateReason(String raw, String fallback) {
        if (raw == null || raw.isBlank()) {
            return fallback;
        }
        String reason = raw.trim();
        if (reason.length() > MAX_REASON_LENGTH || hasControlChars(reason)) {
            throw new IllegalArgumentException("reason 长度不能超过 256 且不得包含控制字符");
        }
        return reason;
    }

    private static boolean hasControlChars(String value) {
        for (int index = 0; index < value.length(); index += 1) {
            char ch = value.charAt(index);
            if (ch < 0x20 || ch == 0x7f) {
                return true;
            }
        }
        return false;
    }

    private record IssuedToken(String raw, String prefix, String hash) {}
}
