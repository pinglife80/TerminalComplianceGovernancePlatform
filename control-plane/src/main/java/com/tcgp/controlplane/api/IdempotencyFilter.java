package com.tcgp.controlplane.api;

import com.tcgp.controlplane.security.TenantContext;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ReadListener;
import jakarta.servlet.ServletException;
import jakarta.servlet.ServletInputStream;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletRequestWrapper;
import jakarta.servlet.http.HttpServletResponse;
import java.io.BufferedReader;
import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.Duration;
import java.time.Instant;
import java.util.HexFormat;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.core.Ordered;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.stereotype.Component;
import org.springframework.web.filter.OncePerRequestFilter;
import org.springframework.web.util.ContentCachingResponseWrapper;
import tools.jackson.databind.ObjectMapper;

/** API 层写请求幂等：同租户、用户、路由与键在 24 小时内返回首次结果。 */
@Component
@Order(Ordered.HIGHEST_PRECEDENCE + 20)
public class IdempotencyFilter extends OncePerRequestFilter {

    private static final Duration TTL = Duration.ofHours(24);
    private static final Duration CLAIM_LEASE = Duration.ofSeconds(30);
    private static final Duration CROSS_REPLICA_WAIT = Duration.ofSeconds(5);
    private static final long CROSS_REPLICA_POLL_MILLIS = 100L;
    private static final String HEADER = "Idempotency-Key";
    private static final int MAX_STORED_BODY_BYTES = 1 << 20;
    private static final Logger LOG = LoggerFactory.getLogger(IdempotencyFilter.class);

    private final ConcurrentHashMap<String, InFlight> requests = new ConcurrentHashMap<>();
    private final ObjectMapper objectMapper;
    private IdempotencyStore idempotencyStore;

    public IdempotencyFilter(ObjectMapper objectMapper) {
        this.objectMapper = objectMapper;
    }

    @Autowired(required = false)
    public void setIdempotencyStore(IdempotencyStore idempotencyStore) {
        this.idempotencyStore = idempotencyStore;
    }

    @Override
    protected boolean shouldNotFilter(HttpServletRequest request) {
        String path = request.getRequestURI();
        if (path.equals("/api/v1/nodes/register") || path.equals("/api/v1/nodes:heartbeat")) {
            // 节点内部注册/心跳使用节点令牌认证，自身按令牌与心跳时间幂等，不要求 Idempotency-Key。
            return true;
        }
        return !"POST".equals(request.getMethod())
                || !path.startsWith("/api/v1/");
    }

    @Override
    protected void doFilterInternal(
            HttpServletRequest request, HttpServletResponse response, FilterChain filterChain)
            throws ServletException, IOException {
        String idempotencyKey = request.getHeader(HEADER);
        if (idempotencyKey == null || idempotencyKey.isBlank() || idempotencyKey.length() > 128) {
            writeError(
                    request,
                    response,
                    HttpStatus.valueOf(422),
                    "VAL_422",
                    "Idempotency-Key 必填且长度不能超过 128",
                    HEADER,
                    "写接口必须提供有效幂等键");
            return;
        }

        byte[] body = request.getInputStream().readAllBytes();
        CachedBodyRequest wrappedRequest = new CachedBodyRequest(request, body);
        String trimmedKey = idempotencyKey.trim();
        String cacheKey = cacheKey(request, trimmedKey);
        String fingerprint = fingerprint(request, body);
        Instant now = Instant.now();
        IdempotencyStore.Key storeKey = storeKey(request, trimmedKey);
        if (idempotencyStore != null && storeKey != null) {
            Optional<IdempotencyStore.StoredResponse> stored = persistedFind(storeKey);
            if (stored.isPresent()) {
                IdempotencyStore.StoredResponse storedResponse = stored.get();
                if (!storedResponse.fingerprint().equals(fingerprint)) {
                    writeError(
                            request,
                            response,
                            HttpStatus.CONFLICT,
                            "CONFLICT_409",
                            "同一幂等键不能用于不同请求",
                            HEADER,
                            "请求摘要与首次请求不一致");
                    return;
                }
                if (storedResponse.expiresAt().isAfter(now)) {
                    replayStored(storedResponse, response);
                    return;
                }
                persistedDelete(storeKey);
            }
        }
        requests.entrySet().removeIf(entry -> entry.getValue().expiresAt().isBefore(now)
                && entry.getValue().result().isDone());

        boolean claimAcquired = false;
        if (idempotencyStore != null && storeKey != null) {
            IdempotencyStore.ClaimOutcome outcome =
                    persistedClaim(storeKey, fingerprint, now.plus(CLAIM_LEASE));
            if (outcome == IdempotencyStore.ClaimOutcome.CONFLICT) {
                writeError(
                        request,
                        response,
                        HttpStatus.CONFLICT,
                        "CONFLICT_409",
                        "同一幂等键不能用于不同请求",
                        HEADER,
                        "请求摘要与首次请求不一致");
                return;
            }
            if (outcome == IdempotencyStore.ClaimOutcome.BUSY) {
                replayPersistedWhileBusy(request, response, storeKey, fingerprint);
                return;
            }
            claimAcquired = true;
        }

        InFlight inFlight = new InFlight(fingerprint, now.plus(TTL), new CompletableFuture<>());
        InFlight existing = requests.putIfAbsent(cacheKey, inFlight);
        if (existing != null) {
            if (claimAcquired && idempotencyStore != null && storeKey != null) {
                persistedRelease(storeKey, fingerprint);
            }
            if (!existing.fingerprint().equals(fingerprint)) {
                writeError(
                        request,
                        response,
                        HttpStatus.CONFLICT,
                        "CONFLICT_409",
                        "同一幂等键不能用于不同请求",
                        HEADER,
                        "请求摘要与首次请求不一致");
                return;
            }
            replay(existing, request, response);
            return;
        }

        ContentCachingResponseWrapper wrappedResponse = new ContentCachingResponseWrapper(response);
        boolean cacheResult = false;
        try {
            filterChain.doFilter(wrappedRequest, wrappedResponse);
            cacheResult = wrappedResponse.getStatus() < 500;
            if (cacheResult) {
                byte[] cachedBody = wrappedResponse.getContentAsByteArray();
                inFlight.result().complete(new CachedResponse(
                        wrappedResponse.getStatus(),
                        wrappedResponse.getContentType(),
                        cachedBody));
                if (idempotencyStore != null
                        && storeKey != null
                        && cachedBody.length <= MAX_STORED_BODY_BYTES) {
                    persistedSave(storeKey, new IdempotencyStore.StoredResponse(
                            fingerprint,
                            wrappedResponse.getStatus(),
                            wrappedResponse.getContentType(),
                            cachedBody,
                            now.plus(TTL)));
                }
            }
        } finally {
            if (!cacheResult) {
                requests.remove(cacheKey, inFlight);
                inFlight.result().completeExceptionally(new IOException("首次写请求未完成"));
            }
            if (claimAcquired && idempotencyStore != null && storeKey != null) {
                persistedRelease(storeKey, fingerprint);
            }
            wrappedResponse.copyBodyToResponse();
        }
    }

    private void replayPersistedWhileBusy(
            HttpServletRequest request,
            HttpServletResponse response,
            IdempotencyStore.Key storeKey,
            String fingerprint)
            throws IOException {
        Instant deadline = Instant.now().plus(CROSS_REPLICA_WAIT);
        while (Instant.now().isBefore(deadline)) {
            Optional<IdempotencyStore.StoredResponse> stored = persistedFind(storeKey);
            if (stored.isPresent()) {
                IdempotencyStore.StoredResponse storedResponse = stored.get();
                if (!storedResponse.fingerprint().equals(fingerprint)) {
                    writeError(
                            request,
                            response,
                            HttpStatus.CONFLICT,
                            "CONFLICT_409",
                            "同一幂等键不能用于不同请求",
                            HEADER,
                            "请求摘要与首次请求不一致");
                    return;
                }
                if (storedResponse.expiresAt().isAfter(Instant.now())) {
                    replayStored(storedResponse, response);
                    return;
                }
                persistedDelete(storeKey);
            }
            try {
                Thread.sleep(CROSS_REPLICA_POLL_MILLIS);
            } catch (InterruptedException ex) {
                Thread.currentThread().interrupt();
                writeError(
                        request,
                        response,
                        HttpStatus.SERVICE_UNAVAILABLE,
                        "DEP_503",
                        "幂等结果等待被中断",
                        HEADER,
                        "请使用原幂等键重试");
                return;
            }
        }
        writeError(
                request,
                response,
                HttpStatus.GATEWAY_TIMEOUT,
                "TIMEOUT_504",
                "首次相同幂等请求尚未完成",
                HEADER,
                "请稍后使用原幂等键重试");
    }

    private void replayStored(
            IdempotencyStore.StoredResponse cached, HttpServletResponse response) throws IOException {
        response.setStatus(cached.status());
        if (cached.contentType() != null) {
            response.setContentType(cached.contentType());
        }
        response.setHeader("Idempotency-Replayed", "true");
        response.getOutputStream().write(cached.body());
    }

    private Optional<IdempotencyStore.StoredResponse> persistedFind(IdempotencyStore.Key key) {
        try {
            return idempotencyStore.find(key);
        } catch (RuntimeException ex) {
            LOG.warn("幂等持久化查询失败，降级为进程内幂等: {}", ex.getClass().getSimpleName());
            return Optional.empty();
        }
    }

    private IdempotencyStore.ClaimOutcome persistedClaim(
            IdempotencyStore.Key key, String fingerprint, Instant leaseUntil) {
        try {
            return idempotencyStore.claim(key, fingerprint, Instant.now(), leaseUntil);
        } catch (RuntimeException ex) {
            LOG.warn("幂等 claim 抢锁失败，降级为进程内幂等: {}", ex.getClass().getSimpleName());
            return IdempotencyStore.ClaimOutcome.ACQUIRED;
        }
    }

    private void persistedRelease(IdempotencyStore.Key key, String fingerprint) {
        try {
            idempotencyStore.release(key, fingerprint);
        } catch (RuntimeException ex) {
            LOG.warn("幂等 claim 释放失败: {}", ex.getClass().getSimpleName());
        }
    }

    private void persistedSave(IdempotencyStore.Key key, IdempotencyStore.StoredResponse stored) {
        try {
            idempotencyStore.save(key, stored);
        } catch (RuntimeException ex) {
            LOG.warn("幂等结果持久化失败，保留进程内幂等: {}", ex.getClass().getSimpleName());
        }
    }

    private void persistedDelete(IdempotencyStore.Key key) {
        try {
            idempotencyStore.delete(key);
        } catch (RuntimeException ex) {
            LOG.warn("幂等过期记录清理失败: {}", ex.getClass().getSimpleName());
        }
    }

    private static IdempotencyStore.Key storeKey(HttpServletRequest request, String idempotencyKey) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String tenant = context != null
                ? context.tenantId().toString()
                : request.getHeader("X-Tenant-Id");
        String region = context != null
                ? context.regionId().toString()
                : request.getHeader("X-Region-Id");
        String user = context != null
                ? context.userId()
                : request.getHeader("X-User-Id");
        if (tenant == null || region == null || user == null || user.isBlank()) {
            return null;
        }
        try {
            UUID.fromString(tenant);
            UUID.fromString(region);
        } catch (IllegalArgumentException ex) {
            return null;
        }
        return new IdempotencyStore.Key(
                tenant,
                region,
                user.trim(),
                request.getMethod(),
                request.getRequestURI(),
                idempotencyKey);
    }

    private void replay(InFlight existing, HttpServletRequest request, HttpServletResponse response)
            throws IOException {
        try {
            CachedResponse cached = existing.result().get(5, TimeUnit.SECONDS);
            if (existing.expiresAt().isBefore(Instant.now())) {
                writeError(
                        request,
                        response,
                        HttpStatus.CONFLICT,
                        "CONFLICT_409",
                        "幂等键已过期，请使用新键",
                        HEADER,
                        "首次结果已超过 24 小时保留期");
                return;
            }
            response.setStatus(cached.status());
            if (cached.contentType() != null) {
                response.setContentType(cached.contentType());
            }
            response.setHeader("Idempotency-Replayed", "true");
            response.getOutputStream().write(cached.body());
        } catch (TimeoutException ex) {
            writeError(
                    request,
                    response,
                    HttpStatus.GATEWAY_TIMEOUT,
                    "TIMEOUT_504",
                    "首次相同幂等请求尚未完成",
                    HEADER,
                    "请稍后使用原幂等键重试");
        } catch (InterruptedException ex) {
            Thread.currentThread().interrupt();
            writeError(
                    request,
                    response,
                    HttpStatus.SERVICE_UNAVAILABLE,
                    "DEP_503",
                    "幂等结果读取中断",
                    HEADER,
                    "请使用原幂等键重试");
        } catch (ExecutionException ex) {
            writeError(
                    request,
                    response,
                    HttpStatus.SERVICE_UNAVAILABLE,
                    "DEP_503",
                    "首次写请求未产生可重放结果",
                    HEADER,
                    "请使用原幂等键重试");
        }
    }

    private void writeError(
            HttpServletRequest request,
            HttpServletResponse response,
            HttpStatus status,
            String code,
            String message,
            String field,
            String reason)
            throws IOException {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        response.setStatus(status.value());
        response.setCharacterEncoding(StandardCharsets.UTF_8.name());
        response.setContentType(MediaType.APPLICATION_JSON_VALUE);
        objectMapper.writeValue(
                response.getWriter(),
                new ApiError(
                        code,
                        message,
                        List.of(new ApiError.Detail(field, reason)),
                        context == null ? request.getHeader("X-Request-Id") : context.requestId(),
                        status == HttpStatus.SERVICE_UNAVAILABLE || status == HttpStatus.GATEWAY_TIMEOUT));
    }

    private static String cacheKey(HttpServletRequest request, String key) {
        TenantContext context = (TenantContext) request.getAttribute(TenantContext.ATTRIBUTE);
        String tenant = context != null
                ? context.tenantId().toString()
                : String.valueOf(request.getHeader("X-Tenant-Id"));
        String region = context != null
                ? context.regionId().toString()
                : String.valueOf(request.getHeader("X-Region-Id"));
        String user = context != null
                ? context.userId()
                : String.valueOf(request.getHeader("X-User-Id"));
        return String.join(
                "|",
                tenant,
                region,
                user,
                request.getMethod(),
                request.getRequestURI(),
                key);
    }

    private static String fingerprint(HttpServletRequest request, byte[] body) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            digest.update(String.valueOf(request.getQueryString()).getBytes(StandardCharsets.UTF_8));
            digest.update((byte) 0);
            return HexFormat.of().formatHex(digest.digest(body));
        } catch (NoSuchAlgorithmException ex) {
            throw new IllegalStateException(ex);
        }
    }

    private record InFlight(String fingerprint, Instant expiresAt, CompletableFuture<CachedResponse> result) {
    }

    private record CachedResponse(int status, String contentType, byte[] body) {
    }

    private static final class CachedBodyRequest extends HttpServletRequestWrapper {
        private final byte[] body;

        private CachedBodyRequest(HttpServletRequest request, byte[] body) {
            super(request);
            this.body = body;
        }

        @Override
        public ServletInputStream getInputStream() {
            ByteArrayInputStream input = new ByteArrayInputStream(body);
            return new ServletInputStream() {
                @Override
                public boolean isFinished() {
                    return input.available() == 0;
                }

                @Override
                public boolean isReady() {
                    return true;
                }

                @Override
                public void setReadListener(ReadListener readListener) {
                    // 同步 BFF 请求不使用异步读取回调。
                }

                @Override
                public int read() {
                    return input.read();
                }
            };
        }

        @Override
        public BufferedReader getReader() {
            return new BufferedReader(new InputStreamReader(getInputStream(), StandardCharsets.UTF_8));
        }
    }
}
