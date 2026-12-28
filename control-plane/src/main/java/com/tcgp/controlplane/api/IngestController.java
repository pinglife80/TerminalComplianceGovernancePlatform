package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import java.time.Instant;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 数据源与采集任务 BFF（FR-ING-04/06/07、系统设计 §5.1/§6.2）：
 * 读需 datasource:read/task:read，写需 datasource:write/task:write；
 * 代理区域数据面持久化接口并写控制面审计，写请求由幂等过滤器要求 Idempotency-Key。
 */
@RestController
@Validated
public class IngestController {

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public IngestController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
    }

    @GetMapping("/api/v1/datasources")
    public ResponseEntity<Map<String, Object>> listDatasources(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) String protocol,
            @RequestParam(required = false) String mode,
            @RequestParam(required = false) Boolean enabled,
            @RequestParam(required = false) String name) {
        authorizationService.require(
                context, Permission.DATASOURCE_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(dataPlaneClient.listDatasources(
                context, context.tenantId(), context.regionId(), page, pageSize,
                protocol, mode, enabled, name));
    }

    @PostMapping("/api/v1/datasources")
    public ResponseEntity<Map<String, Object>> createDatasource(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) Map<String, Object> request) {
        authorizationService.require(
                context, Permission.DATASOURCE_WRITE, context.tenantId(), context.regionId());
        requireBody(request);
        Map<String, Object> created = dataPlaneClient.createDatasource(
                context, context.tenantId(), context.regionId(), request);
        String datasourceId = text(created.get("datasourceId"));
        audit(context, "datasource.create", "datasource:" + datasourceId,
                "name=" + text(created.get("name"))
                        + ";protocol=" + text(created.get("protocol"))
                        + ";mode=" + text(created.get("mode"))
                        + ";sourceId=" + text(created.get("sourceId"))
                        + ";enabled=" + text(created.get("enabled"))
                        + ";version=" + text(created.get("version")));
        return ResponseEntity.status(HttpStatus.CREATED).body(created);
    }

    @GetMapping("/api/v1/datasources/{datasourceId}")
    public ResponseEntity<Map<String, Object>> getDatasource(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String datasourceId) {
        authorizationService.require(
                context, Permission.DATASOURCE_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(dataPlaneClient.getDatasource(
                context, context.tenantId(), context.regionId(), normalized(datasourceId, "datasourceId")));
    }

    @PatchMapping("/api/v1/datasources/{datasourceId}")
    public ResponseEntity<Map<String, Object>> updateDatasource(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String datasourceId,
            @RequestBody(required = false) Map<String, Object> request) {
        authorizationService.require(
                context, Permission.DATASOURCE_WRITE, context.tenantId(), context.regionId());
        requireBody(request);
        String id = normalized(datasourceId, "datasourceId");
        Map<String, Object> updated = dataPlaneClient.updateDatasource(
                context, context.tenantId(), context.regionId(), id, request);
        audit(context, "datasource.update", "datasource:" + id,
                "fields=" + String.join(",", sortedKeys(request))
                        + ";version=" + text(updated.get("version"))
                        + ";enabled=" + text(updated.get("enabled")));
        return ResponseEntity.ok(updated);
    }

    @PostMapping("/api/v1/datasources/{datasourceId}/test")
    public ResponseEntity<Map<String, Object>> testDatasource(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String datasourceId) {
        authorizationService.require(
                context, Permission.DATASOURCE_WRITE, context.tenantId(), context.regionId());
        String id = normalized(datasourceId, "datasourceId");
        Map<String, Object> result = dataPlaneClient.testDatasource(
                context, context.tenantId(), context.regionId(), id);
        audit(context, "datasource.test", "datasource:" + id,
                "reachable=" + text(result.get("reachable"))
                        + ";statusCode=" + text(result.get("statusCode"))
                        + ";latencyMs=" + text(result.get("latencyMs")));
        return ResponseEntity.ok(result);
    }

    @GetMapping("/api/v1/datasources/{datasourceId}/tasks")
    public ResponseEntity<Map<String, Object>> listTasks(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String datasourceId,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize) {
        authorizationService.require(
                context, Permission.TASK_READ, context.tenantId(), context.regionId());
        String id = normalized(datasourceId, "datasourceId");
        return ResponseEntity.ok(dataPlaneClient.listDatasourceTasks(
                context, context.tenantId(), context.regionId(), id, page, pageSize));
    }

    @PostMapping("/api/v1/datasources/{datasourceId}/tasks")
    public ResponseEntity<Map<String, Object>> createTask(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String datasourceId,
            @RequestBody(required = false) Map<String, Object> request) {
        authorizationService.require(
                context, Permission.TASK_WRITE, context.tenantId(), context.regionId());
        requireBody(request);
        String id = normalized(datasourceId, "datasourceId");
        Map<String, Object> created = dataPlaneClient.createTask(
                context, context.tenantId(), context.regionId(), id, request);
        audit(context, "task.create", "task:" + text(created.get("taskId")),
                "datasourceId=" + id
                        + ";name=" + text(created.get("name"))
                        + ";cron=" + text(created.get("cron"))
                        + ";timezone=" + text(created.get("timezone"))
                        + ";enabled=" + text(created.get("enabled"))
                        + ";version=" + text(created.get("version")));
        return ResponseEntity.status(HttpStatus.CREATED).body(created);
    }

    @GetMapping("/api/v1/tasks/{taskId}")
    public ResponseEntity<Map<String, Object>> getTask(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String taskId) {
        authorizationService.require(
                context, Permission.TASK_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(dataPlaneClient.getTask(
                context, context.tenantId(), context.regionId(), normalized(taskId, "taskId")));
    }

    @PatchMapping("/api/v1/tasks/{taskId}")
    public ResponseEntity<Map<String, Object>> updateTask(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String taskId,
            @RequestBody(required = false) Map<String, Object> request) {
        authorizationService.require(
                context, Permission.TASK_WRITE, context.tenantId(), context.regionId());
        requireBody(request);
        String id = normalized(taskId, "taskId");
        Map<String, Object> updated = dataPlaneClient.updateTask(
                context, context.tenantId(), context.regionId(), id, request);
        audit(context, "task.update", "task:" + id,
                "fields=" + String.join(",", sortedKeys(request))
                        + ";enabled=" + text(updated.get("enabled"))
                        + ";version=" + text(updated.get("version")));
        return ResponseEntity.ok(updated);
    }

    @PostMapping("/api/v1/tasks/{taskId}:run")
    public ResponseEntity<Map<String, Object>> runTask(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String taskId) {
        authorizationService.require(
                context, Permission.TASK_WRITE, context.tenantId(), context.regionId());
        String id = normalized(taskId, "taskId");
        Map<String, Object> run = dataPlaneClient.runTask(
                context, context.tenantId(), context.regionId(), id);
        audit(context, "task.run", "task:" + id + "/run:" + text(run.get("runId")),
                "status=" + text(run.get("status"))
                        + ";trigger=" + text(run.get("trigger"))
                        + ";attempt=" + text(run.get("attempt"))
                        + ";eventsIngested=" + text(run.get("eventsIngested")));
        return ResponseEntity.ok(run);
    }

    @GetMapping("/api/v1/tasks/{taskId}/runs")
    public ResponseEntity<Map<String, Object>> listTaskRuns(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String taskId,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) String status) {
        authorizationService.require(
                context, Permission.TASK_READ, context.tenantId(), context.regionId());
        String id = normalized(taskId, "taskId");
        return ResponseEntity.ok(dataPlaneClient.listTaskRuns(
                context, context.tenantId(), context.regionId(), id, page, pageSize, status));
    }

    @PostMapping("/api/v1/tasks/{taskId}/runs/{runId}:retry")
    public ResponseEntity<Map<String, Object>> retryTaskRun(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String taskId,
            @PathVariable String runId) {
        authorizationService.require(
                context, Permission.TASK_WRITE, context.tenantId(), context.regionId());
        String id = normalized(taskId, "taskId");
        String run = normalized(runId, "runId");
        Map<String, Object> outcome = dataPlaneClient.retryTaskRun(
                context, context.tenantId(), context.regionId(), id, run);
        audit(context, "task.run.retry", "task:" + id + "/run:" + text(outcome.get("runId")),
                "retryOf=" + run
                        + ";status=" + text(outcome.get("status"))
                        + ";attempt=" + text(outcome.get("attempt"))
                        + ";eventsIngested=" + text(outcome.get("eventsIngested")));
        return ResponseEntity.ok(outcome);
    }

    @GetMapping("/api/v1/ingest/dead-letters")
    public ResponseEntity<Map<String, Object>> listDeadLetters(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(defaultValue = "50") @Min(1) @Max(200) int limit,
            @RequestParam(defaultValue = "0") @Min(0) @Max(100000) int offset,
            @RequestParam(required = false) String sourceId,
            @RequestParam(required = false) String replayState) {
        authorizationService.require(
                context, Permission.TASK_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(dataPlaneClient.listDeadLetters(
                context, context.tenantId(), context.regionId(),
                limit, offset, sourceId, replayState));
    }

    @GetMapping("/api/v1/ingest/dead-letters/{eventId}")
    public ResponseEntity<Map<String, Object>> getDeadLetter(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String eventId) {
        authorizationService.require(
                context, Permission.TASK_READ, context.tenantId(), context.regionId());
        String id = normalized(eventId, "eventId");
        return ResponseEntity.ok(dataPlaneClient.getDeadLetter(
                context, context.tenantId(), context.regionId(), id));
    }

    @PostMapping("/api/v1/ingest/dead-letters/{eventId}:replay")
    public ResponseEntity<Map<String, Object>> replayDeadLetter(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String eventId) {
        authorizationService.require(
                context, Permission.TASK_WRITE, context.tenantId(), context.regionId());
        String id = normalized(eventId, "eventId");
        Map<String, Object> outcome = dataPlaneClient.replayDeadLetter(
                context, context.tenantId(), context.regionId(), id);
        audit(context, "ingest.dead_letter.replay", "dead-letter:" + id,
                "outcome=" + text(outcome.get("outcome"))
                        + ";replayed=" + text(outcome.get("replayed"))
                        + ";alreadyReplayed=" + text(outcome.get("alreadyReplayed"))
                        + ";attempts=" + text(outcome.get("attempts")));
        return ResponseEntity.ok(outcome);
    }

    private static void requireBody(Map<String, Object> body) {
        if (body == null || body.isEmpty()) {
            throw new IllegalArgumentException("请求正文不能为空");
        }
    }

    private static String normalized(String value, String field) {
        String trimmed = value == null ? "" : value.trim();
        if (trimmed.isEmpty() || trimmed.length() > 128 || trimmed.contains("/")
                || trimmed.contains(" ")) {
            throw new IllegalArgumentException(field + " 非法");
        }
        return trimmed;
    }

    private static String text(Object value) {
        return value == null ? "" : String.valueOf(value);
    }

    private static Set<String> sortedKeys(Map<String, Object> body) {
        Set<String> keys = new LinkedHashSet<>();
        if (body != null) {
            body.keySet().stream().sorted().forEach(keys::add);
        }
        return keys;
    }

    private void audit(TenantContext context, String action, String resource, String afterState) {
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                resource,
                null,
                afterState,
                "ALLOW",
                "",
                context.requestId(),
                context.userAgent(),
                Instant.now()));
    }
}
