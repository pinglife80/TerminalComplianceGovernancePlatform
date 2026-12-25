package com.tcgp.controlplane.node;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.security.TenantContext;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.security.SecureRandom;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.util.Base64;
import java.util.HexFormat;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import java.util.regex.Pattern;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;
import tools.jackson.databind.ObjectMapper;

/**
 * 节点治理服务（FR-GOV-04、系统设计 §5.11/§6.2/§8.1）：
 * 一次性注册令牌签发与消费、节点注册与密钥轮换、心跳/版本/容量上报、优雅下线（drain/resume）、
 * 升级目标收敛与吊销；心跳健康由最近心跳时间派生，所有管理操作写审计。
 */
@Service
public class NodeService {

    private static final Pattern NODE_ID_PATTERN = Pattern.compile("^[A-Za-z0-9_.:-]{1,128}$");
    private static final Pattern ROLE_PATTERN = Pattern.compile("^[A-Z_]{1,32}$");
    private static final Pattern VERSION_PATTERN = Pattern.compile("^[A-Za-z0-9_.:-]{1,64}$");
    private static final Set<String> ROLES = Set.of(
            "CONTROL_PLANE", "GATEWAY", "DATA_PLANE", "INGEST", "DETECTION", "ENFORCEMENT");
    private static final Set<String> STATUSES = Set.of(
            Node.STATUS_PENDING, Node.STATUS_ONLINE, Node.STATUS_DRAINING,
            Node.STATUS_DRAINED, Node.STATUS_UPGRADING, Node.STATUS_REVOKED);
    private static final long MIN_TOKEN_TTL_SECONDS = 60;
    private static final long MAX_TOKEN_TTL_SECONDS = 86400;
    private static final long DEFAULT_TOKEN_TTL_SECONDS = 3600;
    private static final int MAX_CAPACITY_BYTES = 8192;

    private final NodeStore store;
    private final AuditSink auditSink;
    private final NodeProperties properties;
    private final Clock clock;
    private final ObjectMapper objectMapper;
    private final SecureRandom random = new SecureRandom();

    public NodeService(
            NodeStore store,
            AuditSink auditSink,
            NodeProperties properties,
            Clock clock,
            ObjectMapper objectMapper) {
        this.store = store;
        this.auditSink = auditSink;
        this.properties = properties;
        this.clock = clock;
        this.objectMapper = objectMapper;
    }

    public NodeRegistrationTokenView issueRegistrationToken(
            TenantContext context, NodeRegistrationTokenRequest request) {
        long ttl = request == null || request.ttlSeconds() == null
                ? DEFAULT_TOKEN_TTL_SECONDS
                : request.ttlSeconds();
        if (ttl < MIN_TOKEN_TTL_SECONDS || ttl > MAX_TOKEN_TTL_SECONDS) {
            throw new IllegalArgumentException("ttlSeconds 必须在 60 到 86400 之间");
        }
        String note = request == null || request.note() == null ? "" : request.note().trim();
        if (note.length() > 256) {
            throw new IllegalArgumentException("note 不能超过 256 字符");
        }
        Instant now = clock.instant();
        String rawToken = randomToken();
        NodeRegistrationToken token = new NodeRegistrationToken(
                UUID.randomUUID(),
                context.tenantId(),
                context.regionId(),
                sha256Hex(rawToken),
                note,
                context.userId(),
                now,
                now.plusSeconds(ttl),
                null,
                null);
        store.saveToken(token);
        audit(context.tenantId(), context.regionId(), context.userId(), context.roles(),
                "node.registration_token.create", "node:registration-token:" + token.tokenId(),
                null,
                "regionId=" + token.regionId()
                        + ";expiresAt=" + token.expiresAt()
                        + ";note=" + note,
                "ALLOW", "", context.requestId(), context.userAgent());
        return new NodeRegistrationTokenView(
                token.tokenId(),
                token.tenantId(),
                token.regionId(),
                rawToken,
                token.note(),
                token.createdAt(),
                token.expiresAt());
    }

    public NodeRegistrationResponse register(
            String rawToken,
            UUID headerTenantId,
            UUID headerRegionId,
            NodeRegistrationRequest request,
            String requestId,
            String userAgent) {
        if (!StringUtils.hasText(rawToken)) {
            throw new NodeAuthException("缺少节点注册令牌");
        }
        NodeSpec spec = validateRegistration(request);
        Instant now = clock.instant();
        String tokenHash = sha256Hex(rawToken.trim());
        UUID tenantId;
        UUID regionId;
        boolean viaOneTimeToken = false;
        Optional<NodeRegistrationToken> maybeToken = store.findTokenByHash(tokenHash);
        if (maybeToken.isPresent()) {
            NodeRegistrationToken registrationToken = maybeToken.get();
            if (registrationToken.usedAt() != null) {
                throw new NodeAuthException("注册令牌已使用");
            }
            if (!now.isBefore(registrationToken.expiresAt())) {
                throw new NodeAuthException("注册令牌已过期");
            }
            if (!store.claimToken(registrationToken.tokenId(), now, spec.nodeId())) {
                throw new NodeAuthException("注册令牌已失效或已被消费");
            }
            tenantId = registrationToken.tenantId();
            regionId = registrationToken.regionId();
            viaOneTimeToken = true;
        } else if (bootstrapTokenMatches(rawToken.trim())) {
            if (headerTenantId == null || headerRegionId == null) {
                throw new NodeAuthException("bootstrap 注册需要有效租户与区域上下文");
            }
            tenantId = headerTenantId;
            regionId = headerRegionId;
        } else {
            throw new NodeAuthException("注册令牌无效");
        }

        Optional<Node> existing = store.findNode(tenantId, spec.nodeId());
        if (existing.isPresent() && Node.STATUS_REVOKED.equals(existing.get().status())
                && !viaOneTimeToken) {
            throw new NodeAuthException("节点已吊销，需使用新的一次性注册令牌重新注册");
        }
        String nodeSecret = randomToken();
        String tokenHashNew = sha256Hex(nodeSecret);
        String before = existing.map(NodeService::summary).orElse(null);
        Node node = new Node(
                tenantId,
                spec.nodeId(),
                spec.name(),
                spec.role(),
                regionId,
                spec.agentVersion(),
                Node.STATUS_PENDING,
                tokenHashNew,
                spec.capacity(),
                null,
                null,
                null,
                null,
                null,
                null,
                now,
                null,
                now,
                existing.map(value -> value.revision() + 1).orElse(1));
        store.saveNode(node);
        audit(tenantId, regionId, "node:" + spec.nodeId(), Set.of(),
                "node.register", "node:" + spec.nodeId(), before, summary(node),
                "ALLOW", "", requestId, userAgent);
        return new NodeRegistrationResponse(view(node, now), nodeSecret);
    }

    /**
     * 节点侧健康快照（FR-ALT-04）：节点令牌认证后返回同租户/区域的节点健康视图，
     * 供区域告警中心评估节点离线；不返回节点密钥哈希。
     */
    public NodePage healthForNode(String rawToken) {
        if (!StringUtils.hasText(rawToken)) {
            throw new NodeAuthException("缺少节点健康查询令牌");
        }
        Node caller = store.findByTokenHash(sha256Hex(rawToken.trim()))
                .orElseThrow(() -> new NodeAuthException("节点令牌无效"));
        if (Node.STATUS_REVOKED.equals(caller.status())) {
            throw new NodeAuthException("节点令牌已吊销");
        }
        Instant now = clock.instant();
        int pageSize = 200;
        List<NodeView> items = store.listNodes(
                        caller.tenantId(), caller.regionId(), null, 0, pageSize)
                .stream()
                .map(node -> view(node, now))
                .toList();
        long total = store.countNodes(caller.tenantId(), caller.regionId(), null);
        return new NodePage(items, 1, pageSize, total);
    }

    public NodeHeartbeatResponse heartbeat(
            String rawToken,
            NodeHeartbeatRequest request,
            String requestId,
            String userAgent) {
        if (!StringUtils.hasText(rawToken)) {
            throw new NodeAuthException("缺少节点心跳令牌");
        }
        if (request == null || !validNodeId(request.nodeId())) {
            throw new IllegalArgumentException("nodeId 必填且仅允许字母、数字、下划线、点、冒号、连字符（1-128 字符）");
        }
        String agentVersion = request.agentVersion() == null ? "" : request.agentVersion().trim();
        if (agentVersion.isEmpty() || !VERSION_PATTERN.matcher(agentVersion).matches()) {
            throw new IllegalArgumentException("agentVersion 必填且格式非法");
        }
        Map<String, Object> capacity = normalizeCapacity(request.capacity());
        Node node = store.findByTokenHash(sha256Hex(rawToken.trim()))
                .orElseThrow(() -> new NodeAuthException("节点令牌无效"));
        if (!node.nodeId().equals(request.nodeId().trim())) {
            throw new NodeAuthException("节点令牌与 nodeId 不匹配");
        }
        if (Node.STATUS_REVOKED.equals(node.status())) {
            throw new NodeAuthException("节点已吊销");
        }
        Instant now = clock.instant();
        String previousStatus = node.status();
        String nextStatus = previousStatus;
        String targetVersion = node.targetVersion();
        if (Node.STATUS_PENDING.equals(previousStatus)) {
            nextStatus = Node.STATUS_ONLINE;
        }
        if (Node.STATUS_UPGRADING.equals(previousStatus)
                && (targetVersion == null || targetVersion.equals(agentVersion))) {
            nextStatus = Node.STATUS_ONLINE;
            targetVersion = null;
        }
        Node updated = new Node(
                node.tenantId(),
                node.nodeId(),
                node.name(),
                node.role(),
                node.regionId(),
                agentVersion,
                nextStatus,
                node.tokenHash(),
                capacity == null ? node.capacity() : capacity,
                targetVersion,
                node.drainReason(),
                node.drainRequestedBy(),
                node.drainRequestedAt(),
                node.upgradeRequestedBy(),
                node.upgradeRequestedAt(),
                node.registeredAt(),
                now,
                now,
                node.revision() + 1);
        store.saveNode(updated);
        if (!nextStatus.equals(previousStatus)) {
            String action = Node.STATUS_UPGRADING.equals(previousStatus)
                    ? "node.upgrade.complete"
                    : "node.online";
            audit(node.tenantId(), node.regionId(), "node:" + node.nodeId(), Set.of(),
                    action, "node:" + node.nodeId(), summary(node), summary(updated),
                    "ALLOW", "", requestId, userAgent);
        }
        return new NodeHeartbeatResponse(
                view(updated, now), updated.status(), updated.targetVersion());
    }

    public NodePage list(TenantContext context, int page, int pageSize, String status) {
        String normalizedStatus = normalizeStatusFilter(status);
        long total = store.countNodes(
                context.tenantId(), context.regionId(), normalizedStatus);
        int offset = (page - 1) * pageSize;
        Instant now = clock.instant();
        List<NodeView> items = store.listNodes(
                        context.tenantId(), context.regionId(), normalizedStatus, offset, pageSize)
                .stream()
                .map(node -> view(node, now))
                .toList();
        return new NodePage(items, page, pageSize, total);
    }

    public NodeView drain(TenantContext context, String nodeId, NodeDrainRequest request) {
        Node node = load(context, nodeId);
        if (Node.STATUS_REVOKED.equals(node.status())) {
            throw new NodeConflictException("已吊销节点不可执行下线");
        }
        String reason = requiredText(request == null ? null : request.reason(), "reason", 500);
        Instant now = clock.instant();
        Node updated = new Node(
                node.tenantId(), node.nodeId(), node.name(), node.role(), node.regionId(),
                node.agentVersion(), Node.STATUS_DRAINING, node.tokenHash(), node.capacity(),
                node.targetVersion(), reason, context.userId(), now,
                node.upgradeRequestedBy(), node.upgradeRequestedAt(),
                node.registeredAt(), node.lastHeartbeatAt(), now, node.revision() + 1);
        store.saveNode(updated);
        audit(context, "node.drain", updated, summary(node));
        return view(updated, now);
    }

    public NodeView resume(TenantContext context, String nodeId, NodeDrainRequest request) {
        Node node = load(context, nodeId);
        if (Node.STATUS_REVOKED.equals(node.status())) {
            throw new NodeConflictException("已吊销节点不可恢复");
        }
        if (Node.STATUS_UPGRADING.equals(node.status())) {
            throw new NodeConflictException("升级中的节点不可恢复上线");
        }
        String reason = request == null || request.reason() == null
                ? "" : request.reason().trim();
        if (reason.length() > 500) {
            throw new IllegalArgumentException("reason 不能超过 500 字符");
        }
        Instant now = clock.instant();
        Node updated = new Node(
                node.tenantId(), node.nodeId(), node.name(), node.role(), node.regionId(),
                node.agentVersion(), Node.STATUS_ONLINE, node.tokenHash(), node.capacity(),
                node.targetVersion(), null, null, null,
                node.upgradeRequestedBy(), node.upgradeRequestedAt(),
                node.registeredAt(), node.lastHeartbeatAt(), now, node.revision() + 1);
        store.saveNode(updated);
        audit(context, "node.resume", updated, summary(node));
        return view(updated, now);
    }

    public NodeView upgrade(TenantContext context, String nodeId, NodeUpgradeRequest request) {
        Node node = load(context, nodeId);
        if (Node.STATUS_REVOKED.equals(node.status())) {
            throw new NodeConflictException("已吊销节点不可升级");
        }
        String targetVersion = requiredText(
                request == null ? null : request.targetVersion(), "targetVersion", 64);
        if (!VERSION_PATTERN.matcher(targetVersion).matches()) {
            throw new IllegalArgumentException("targetVersion 格式非法");
        }
        String reason = request == null || request.reason() == null
                ? "" : request.reason().trim();
        if (reason.length() > 500) {
            throw new IllegalArgumentException("reason 不能超过 500 字符");
        }
        Instant now = clock.instant();
        Node updated = new Node(
                node.tenantId(), node.nodeId(), node.name(), node.role(), node.regionId(),
                node.agentVersion(), Node.STATUS_UPGRADING, node.tokenHash(), node.capacity(),
                targetVersion, node.drainReason(), node.drainRequestedBy(), node.drainRequestedAt(),
                context.userId(), now, node.registeredAt(), node.lastHeartbeatAt(), now,
                node.revision() + 1);
        store.saveNode(updated);
        audit(context, "node.upgrade", updated, summary(node));
        return view(updated, now);
    }

    public NodeView revoke(TenantContext context, String nodeId, NodeDrainRequest request) {
        Node node = load(context, nodeId);
        String reason = requiredText(request == null ? null : request.reason(), "reason", 500);
        Instant now = clock.instant();
        String tokenHash = sha256Hex("revoked:" + node.nodeId() + ":" + UUID.randomUUID());
        Node updated = new Node(
                node.tenantId(), node.nodeId(), node.name(), node.role(), node.regionId(),
                node.agentVersion(), Node.STATUS_REVOKED, tokenHash, node.capacity(),
                null, reason, context.userId(), now, null, null,
                node.registeredAt(), node.lastHeartbeatAt(), now, node.revision() + 1);
        store.saveNode(updated);
        audit(context, "node.revoke", updated, summary(node));
        return view(updated, now);
    }

    private Node load(TenantContext context, String nodeId) {
        if (!validNodeId(nodeId)) {
            throw new IllegalArgumentException("nodeId 格式非法");
        }
        Node node = store.findNode(context.tenantId(), nodeId.trim())
                .orElseThrow(() -> new NodeNotFoundException(nodeId));
        if (!node.regionId().equals(context.regionId())) {
            throw new NodeNotFoundException(nodeId);
        }
        return node;
    }

    private NodeView view(Node node, Instant now) {
        return NodeView.from(node, healthOf(node, now));
    }

    private String healthOf(Node node, Instant now) {
        if (Node.STATUS_REVOKED.equals(node.status())) {
            return "REVOKED";
        }
        if (node.lastHeartbeatAt() == null) {
            return "UNKNOWN";
        }
        Duration timeout = properties.effectiveHeartbeatTimeout();
        if (now.minus(timeout).isAfter(node.lastHeartbeatAt())) {
            return "OFFLINE";
        }
        return "ONLINE";
    }

    private boolean bootstrapTokenMatches(String rawToken) {
        String expected = properties.getBootstrapToken();
        if (!StringUtils.hasText(expected)) {
            return false;
        }
        return MessageDigest.isEqual(
                expected.getBytes(StandardCharsets.UTF_8),
                rawToken.getBytes(StandardCharsets.UTF_8));
    }

    private NodeSpec validateRegistration(NodeRegistrationRequest request) {
        if (request == null) {
            throw new IllegalArgumentException("注册请求不能为空");
        }
        if (!validNodeId(request.nodeId())) {
            throw new IllegalArgumentException("nodeId 必填且仅允许字母、数字、下划线、点、冒号、连字符（1-128 字符）");
        }
        String nodeId = request.nodeId().trim();
        String name = request.name() == null || request.name().isBlank()
                ? nodeId : request.name().trim();
        if (name.length() > 128) {
            throw new IllegalArgumentException("name 不能超过 128 字符");
        }
        String role = request.role() == null ? "" : request.role().trim().toUpperCase(Locale.ROOT);
        if (!ROLE_PATTERN.matcher(role).matches() || !ROLES.contains(role)) {
            throw new IllegalArgumentException("role 必须为合法节点角色");
        }
        String agentVersion = request.agentVersion() == null ? "" : request.agentVersion().trim();
        if (agentVersion.isEmpty() || !VERSION_PATTERN.matcher(agentVersion).matches()) {
            throw new IllegalArgumentException("agentVersion 必填且格式非法");
        }
        return new NodeSpec(
                nodeId, name, role, agentVersion, normalizeCapacity(request.capacity()));
    }

    private Map<String, Object> normalizeCapacity(Map<String, Object> capacity) {
        if (capacity == null) {
            return Map.of();
        }
        if (capacity.size() > 32) {
            throw new IllegalArgumentException("capacity 条目不能超过 32 个");
        }
        Map<String, Object> copied = new LinkedHashMap<>();
        for (Map.Entry<String, Object> entry : capacity.entrySet()) {
            if (entry.getKey() == null || entry.getKey().isBlank() || entry.getKey().length() > 64) {
                throw new IllegalArgumentException("capacity 键必须为 1-64 字符");
            }
            copied.put(entry.getKey(), entry.getValue());
        }
        try {
            String encoded = objectMapper.writeValueAsString(copied);
            if (encoded.getBytes(StandardCharsets.UTF_8).length > MAX_CAPACITY_BYTES) {
                throw new IllegalArgumentException("capacity 序列化后不能超过 8KB");
            }
        } catch (IllegalArgumentException ex) {
            throw ex;
        } catch (RuntimeException ex) {
            throw new IllegalArgumentException("capacity 无法序列化");
        }
        return java.util.Collections.unmodifiableMap(copied);
    }

    private static boolean validNodeId(String nodeId) {
        return nodeId != null && NODE_ID_PATTERN.matcher(nodeId.trim()).matches();
    }

    private static String normalizeStatusFilter(String raw) {
        if (!StringUtils.hasText(raw)) {
            return null;
        }
        String normalized = raw.trim().toUpperCase(Locale.ROOT);
        if (!STATUSES.contains(normalized)) {
            throw new IllegalArgumentException("status 取值非法");
        }
        return normalized;
    }

    private static String requiredText(String raw, String field, int maxLength) {
        String value = raw == null ? "" : raw.trim();
        if (value.isEmpty() || value.length() > maxLength) {
            throw new IllegalArgumentException(field + " 长度必须在 1 到 " + maxLength + " 之间");
        }
        return value;
    }

    private String randomToken() {
        byte[] bytes = new byte[32];
        random.nextBytes(bytes);
        return Base64.getUrlEncoder().withoutPadding().encodeToString(bytes);
    }

    private static String sha256Hex(String value) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            return HexFormat.of().formatHex(digest.digest(value.getBytes(StandardCharsets.UTF_8)));
        } catch (NoSuchAlgorithmException ex) {
            throw new IllegalStateException("SHA-256 不可用", ex);
        }
    }

    private static String summary(Node node) {
        return "nodeId=" + node.nodeId()
                + ";role=" + node.role()
                + ";regionId=" + node.regionId()
                + ";agentVersion=" + node.agentVersion()
                + ";status=" + node.status()
                + ";targetVersion=" + (node.targetVersion() == null ? "" : node.targetVersion())
                + ";revision=" + node.revision();
    }

    private void audit(TenantContext context, String action, Node node, String beforeState) {
        audit(context.tenantId(), context.regionId(), context.userId(), context.roles(),
                action, "node:" + node.nodeId(), beforeState, summary(node),
                "ALLOW", "", context.requestId(), context.userAgent());
    }

    private void audit(
            UUID tenantId,
            UUID regionId,
            String actor,
            Set<com.tcgp.controlplane.security.Role> roles,
            String action,
            String resource,
            String beforeState,
            String afterState,
            String decision,
            String reason,
            String requestId,
            String userAgent) {
        auditSink.record(new AuditEvent(
                tenantId,
                regionId,
                actor,
                roles,
                action,
                resource,
                beforeState,
                afterState,
                decision,
                reason,
                requestId,
                userAgent,
                Instant.now()));
    }

    private record NodeSpec(
            String nodeId,
            String name,
            String role,
            String agentVersion,
            Map<String, Object> capacity) {}
}
