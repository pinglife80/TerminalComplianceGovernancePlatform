package com.tcgp.controlplane.api;

import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.bff.DataPlaneClient.ActionItem;
import com.tcgp.controlplane.bff.DataPlaneClient.AlertItem;
import com.tcgp.controlplane.node.NodePage;
import com.tcgp.controlplane.node.NodeService;
import com.tcgp.controlplane.node.NodeView;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.annotation.PreDestroy;
import java.io.IOException;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.ScheduledFuture;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicLong;
import org.springframework.http.MediaType;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.servlet.mvc.method.annotation.SseEmitter;

/**
 * 门户实时事件流（FR-POR-03、系统设计 §5.12）：以 SSE 推送当前租户/区域的告警、处置状态与节点状态增量。
 *
 * <p>连接前校验 alert:read 权限，事件按当前会话租户/区域向区域数据面/节点服务查询，下游与数据面
 * 再次校验数据域；事件负载仅包含标识、状态、级别与版本等摘要，不包含 L3 明文或设备明细。
 * 断线后由门户按 1s 至 30s 指数退避重连，并按事件 id 去重；连续失败降级为轮询。
 */
@RestController
public class EventStreamController {

    private static final long POLL_INTERVAL_MS = 2_000;
    private static final long HEARTBEAT_INTERVAL_MS = 10_000;
    private static final long SSE_TIMEOUT_MS = 0L;
    private static final int MAX_EVENTS_PER_POLL = 50;

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final NodeService nodeService;
    private final ScheduledExecutorService scheduler = Executors.newScheduledThreadPool(4, runnable -> {
        Thread thread = new Thread(runnable, "bff-event-stream");
        thread.setDaemon(true);
        return thread;
    });

    public EventStreamController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            NodeService nodeService) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.nodeService = nodeService;
    }

    @PreDestroy
    void shutdown() {
        scheduler.shutdownNow();
    }

    @GetMapping(value = "/api/v1/bff/events", produces = MediaType.TEXT_EVENT_STREAM_VALUE)
    public SseEmitter events(@RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.ALERT_READ, context.tenantId(), context.regionId());
        boolean emitActions = hasPermission(context, Permission.ENFORCEMENT_READ);
        boolean emitNodes = hasPermission(context, Permission.NODE_READ);
        SseEmitter emitter = new SseEmitter(SSE_TIMEOUT_MS);
        Set<String> seen = ConcurrentHashMap.newKeySet();
        AtomicBoolean closed = new AtomicBoolean(false);
        AtomicLong lastHeartbeat = new AtomicLong(0);
        AtomicBoolean readySent = new AtomicBoolean(false);
        AtomicBoolean degradedSent = new AtomicBoolean(false);
        String scopeId = context.tenantId() + ":" + context.regionId();

        Runnable poll = () -> {
            if (closed.get()) {
                return;
            }
            try {
                if (readySent.compareAndSet(false, true)) {
                    Map<String, Object> ready = new LinkedHashMap<>();
                    ready.put("tenantId", context.tenantId().toString());
                    ready.put("regionId", context.regionId().toString());
                    ready.put("scope", scopeId);
                    ready.put("mode", "sse");
                    emitter.send(SseEmitter.event()
                            .id("ready:" + scopeId + ":" + Instant.now().toEpochMilli())
                            .name("ready")
                            .data(ready, MediaType.APPLICATION_JSON));
                }
                boolean degraded = false;
                try {
                    emitAlerts(context, emitter, seen);
                    if (emitActions) {
                        emitActions(context, emitter, seen);
                    }
                } catch (RuntimeException ex) {
                    degraded = true;
                }
                if (emitNodes) {
                    try {
                        emitNodes(context, emitter, seen);
                    } catch (RuntimeException ex) {
                        degraded = true;
                    }
                }
                if (degraded && degradedSent.compareAndSet(false, true)) {
                    Map<String, Object> payload = new LinkedHashMap<>();
                    payload.put("code", "UPSTREAM_UNAVAILABLE");
                    payload.put("message", "区域数据面或节点服务暂不可用，门户将按轮询降级");
                    payload.put("tenantId", context.tenantId().toString());
                    payload.put("regionId", context.regionId().toString());
                    emitter.send(SseEmitter.event()
                            .id("degraded:" + scopeId + ":" + Instant.now().toEpochMilli())
                            .name("degraded")
                            .data(payload, MediaType.APPLICATION_JSON));
                }
                if (!degraded) {
                    degradedSent.set(false);
                }
                long now = System.currentTimeMillis();
                long previous = lastHeartbeat.get();
                if (now - previous >= HEARTBEAT_INTERVAL_MS && lastHeartbeat.compareAndSet(previous, now)) {
                    Map<String, Object> heartbeat = new LinkedHashMap<>();
                    heartbeat.put("tenantId", context.tenantId().toString());
                    heartbeat.put("regionId", context.regionId().toString());
                    heartbeat.put("at", Instant.now().toString());
                    emitter.send(SseEmitter.event()
                            .id("heartbeat:" + scopeId + ":" + now)
                            .name("heartbeat")
                            .data(heartbeat, MediaType.APPLICATION_JSON));
                }
            } catch (IOException | RuntimeException ex) {
                closed.set(true);
                emitter.completeWithError(ex);
            }
        };

        ScheduledFuture<?> future = scheduler.scheduleWithFixedDelay(
                poll, 0, POLL_INTERVAL_MS, TimeUnit.MILLISECONDS);
        Runnable cleanup = () -> {
            if (closed.compareAndSet(false, true)) {
                future.cancel(true);
            }
        };
        emitter.onCompletion(cleanup);
        emitter.onTimeout(cleanup);
        emitter.onError(error -> cleanup.run());
        return emitter;
    }

    private void emitAlerts(TenantContext context, SseEmitter emitter, Set<String> seen)
            throws IOException {
        DataPlaneClient.DataPlanePage<AlertItem> page = dataPlaneClient.listAlerts(
                context,
                context.tenantId(),
                context.regionId(),
                1,
                MAX_EVENTS_PER_POLL,
                null,
                null,
                null);
        if (page == null || page.items() == null) {
            return;
        }
        for (AlertItem alert : page.items()) {
            if (alert == null || alert.alertId() == null) {
                continue;
            }
            String eventId = "alert:" + alert.alertId() + ":" + alert.version();
            if (!seen.add(eventId)) {
                continue;
            }
            Map<String, Object> payload = new LinkedHashMap<>();
            payload.put("eventId", eventId);
            payload.put("type", "alert");
            payload.put("tenantId", context.tenantId().toString());
            payload.put("regionId", context.regionId().toString());
            payload.put("alertId", alert.alertId());
            payload.put("source", alert.source());
            payload.put("kind", alert.kind());
            payload.put("level", alert.level());
            payload.put("state", alert.state());
            payload.put("occurrences", alert.occurrences());
            payload.put("lastSeenAt", alert.lastSeenAt() == null ? null : alert.lastSeenAt().toString());
            payload.put("version", alert.version());
            emitter.send(SseEmitter.event()
                    .id(eventId)
                    .name("alert")
                    .data(payload, MediaType.APPLICATION_JSON));
        }
    }

    private void emitActions(TenantContext context, SseEmitter emitter, Set<String> seen)
            throws IOException {
        DataPlaneClient.DataPlanePage<ActionItem> page = dataPlaneClient.listActions(
                context,
                context.tenantId(),
                context.regionId(),
                1,
                MAX_EVENTS_PER_POLL,
                null);
        if (page == null || page.items() == null) {
            return;
        }
        for (ActionItem action : page.items()) {
            if (action == null || action.actionId() == null) {
                continue;
            }
            String stamp = action.updatedAt() == null ? "" : action.updatedAt().toString();
            String eventId = "action:" + action.actionId() + ":" + action.state() + ":" + stamp;
            if (!seen.add(eventId)) {
                continue;
            }
            Map<String, Object> payload = new LinkedHashMap<>();
            payload.put("eventId", eventId);
            payload.put("type", "action");
            payload.put("tenantId", context.tenantId().toString());
            payload.put("regionId", context.regionId().toString());
            payload.put("actionId", action.actionId());
            payload.put("actionType", action.actionType());
            payload.put("state", action.state());
            payload.put("approvalState", action.approvalState());
            payload.put("updatedAt", stamp);
            emitter.send(SseEmitter.event()
                    .id(eventId)
                    .name("action")
                    .data(payload, MediaType.APPLICATION_JSON));
        }
    }

    private void emitNodes(TenantContext context, SseEmitter emitter, Set<String> seen)
            throws IOException {
        NodePage page = nodeService.list(context, 1, MAX_EVENTS_PER_POLL, null);
        if (page == null || page.items() == null) {
            return;
        }
        for (NodeView node : page.items()) {
            if (node == null || node.nodeId() == null) {
                continue;
            }
            String eventId = "node:" + node.nodeId() + ":" + node.status() + ":"
                    + node.health() + ":" + node.revision();
            if (!seen.add(eventId)) {
                continue;
            }
            Map<String, Object> payload = new LinkedHashMap<>();
            payload.put("eventId", eventId);
            payload.put("type", "node");
            payload.put("tenantId", context.tenantId().toString());
            payload.put("regionId", context.regionId().toString());
            payload.put("nodeId", node.nodeId());
            payload.put("role", node.role());
            payload.put("status", node.status());
            payload.put("health", node.health());
            payload.put("revision", node.revision());
            emitter.send(SseEmitter.event()
                    .id(eventId)
                    .name("node")
                    .data(payload, MediaType.APPLICATION_JSON));
        }
    }

    private static boolean hasPermission(TenantContext context, Permission permission) {
        return context.roles().stream().anyMatch((Role role) -> role.allows(permission));
    }
}
