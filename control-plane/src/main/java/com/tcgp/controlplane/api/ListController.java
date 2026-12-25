package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import org.springframework.http.CacheControl;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 名单高级能力 BFF 接口：代理区域数据面名单读写，执行 RBAC、租户/区域范围校验与
 * 控制面审计；响应仅含脱敏条目与 HMAC 索引，不返回 L3 明文（FR-POL-03~06、§5.6）。
 */
@RestController
@Validated
public class ListController {

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public ListController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
    }

    @GetMapping("/api/v1/lists")
    public ResponseEntity<?> list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) String state,
            @RequestParam(required = false) String name) {
        authorizationService.require(
                context, Permission.LIST_READ, context.tenantId(), context.regionId());
        String normalizedState = state == null ? "" : state.trim().toUpperCase();
        String normalizedName = name == null ? "" : name.trim();
        return ResponseEntity.ok(dataPlaneClient.listLists(
                context,
                context.tenantId(),
                context.regionId(),
                page,
                pageSize,
                normalizedState,
                normalizedName));
    }

    @PostMapping("/api/v1/lists")
    public ResponseEntity<?> create(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) Map<String, Object> request) {
        authorizationService.require(
                context, Permission.LIST_WRITE, context.tenantId(), context.regionId());
        if (request == null || request.isEmpty()) {
            return invalid(context, "request", "请求正文不能为空");
        }
        Map<String, Object> result = dataPlaneClient.createList(
                context, context.tenantId(), context.regionId(), request);
        String listId = stringValue(result.get("listId"));
        audit(context, "list.create", "list:" + listId,
                "name=" + stringValue(result.get("name"))
                        + ";matchType=" + stringValue(result.get("matchType"))
                        + ";targetRegions=" + result.get("targetRegions"));
        return ResponseEntity.status(HttpStatus.CREATED).body(result);
    }

    @PostMapping("/api/v1/lists:reclaim")
    public ResponseEntity<?> reclaim(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.LIST_WRITE, context.tenantId(), context.regionId());
        Map<String, Object> result = dataPlaneClient.reclaimLists(
                context, context.tenantId(), context.regionId());
        audit(context, "lists.reclaim", "lists",
                "expiredEntries=" + stringValue(result.get("expiredEntries"))
                        + ";expiredLists=" + stringValue(result.get("expiredLists")));
        return ResponseEntity.ok(result);
    }

    @GetMapping("/api/v1/lists/{listId}")
    public ResponseEntity<?> detail(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String listId) {
        authorizationService.require(
                context, Permission.LIST_READ, context.tenantId(), context.regionId());
        String normalizedListId = normalizeListId(listId);
        if (normalizedListId == null) {
            return invalid(context, "listId", "listId 长度必须在 1 到 128 之间");
        }
        return ResponseEntity.ok(dataPlaneClient.getList(
                context, context.tenantId(), context.regionId(), normalizedListId));
    }

    @GetMapping("/api/v1/lists/{listId}/entries")
    public ResponseEntity<?> entries(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String listId,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) String state) {
        authorizationService.require(
                context, Permission.LIST_READ, context.tenantId(), context.regionId());
        String normalizedListId = normalizeListId(listId);
        if (normalizedListId == null) {
            return invalid(context, "listId", "listId 长度必须在 1 到 128 之间");
        }
        String normalizedState = state == null ? "" : state.trim().toUpperCase();
        return ResponseEntity.ok(dataPlaneClient.listListEntries(
                context,
                context.tenantId(),
                context.regionId(),
                normalizedListId,
                page,
                pageSize,
                normalizedState));
    }

    @GetMapping("/api/v1/lists/{listId}/export")
    public ResponseEntity<?> exportEntries(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String listId,
            @RequestParam(required = false) String state) {
        authorizationService.require(
                context, Permission.LIST_READ, context.tenantId(), context.regionId());
        String normalizedListId = normalizeListId(listId);
        if (normalizedListId == null) {
            return invalid(context, "listId", "listId 长度必须在 1 到 128 之间");
        }
        String normalizedState = state == null ? "" : state.trim().toUpperCase();
        String csv = dataPlaneClient.exportListEntries(
                context, context.tenantId(), context.regionId(), normalizedListId, normalizedState);
        audit(context, "list.export", "list:" + normalizedListId,
                "state=" + normalizedState + ";bytes="
                        + csv.getBytes(StandardCharsets.UTF_8).length);
        return ResponseEntity.ok()
                .contentType(MediaType.parseMediaType("text/csv; charset=utf-8"))
                .header(HttpHeaders.CONTENT_DISPOSITION, "attachment; filename=\"list-export.csv\"")
                .cacheControl(CacheControl.noStore())
                .body(csv);
    }

    @PostMapping("/api/v1/lists/{listId}/entries:batch")
    public ResponseEntity<?> batchEntries(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String listId,
            @RequestBody(required = false) Map<String, Object> request) {
        authorizationService.require(
                context, Permission.LIST_WRITE, context.tenantId(), context.regionId());
        String normalizedListId = normalizeListId(listId);
        if (normalizedListId == null) {
            return invalid(context, "listId", "listId 长度必须在 1 到 128 之间");
        }
        if (request == null || request.isEmpty()) {
            return invalid(context, "request", "请求正文不能为空");
        }
        Map<String, Object> result = dataPlaneClient.batchListEntries(
                context, context.tenantId(), context.regionId(), normalizedListId, request);
        audit(context, "list.entries.batch", "list:" + normalizedListId,
                "mode=" + stringValue(result.get("mode"))
                        + ";total=" + stringValue(result.get("total"))
                        + ";created=" + stringValue(result.get("created"))
                        + ";updated=" + stringValue(result.get("updated"))
                        + ";skipped=" + stringValue(result.get("skipped"))
                        + ";failed=" + stringValue(result.get("failed")));
        return ResponseEntity.ok(result);
    }

    @PostMapping("/api/v1/lists/{listId}/entries:import")
    public ResponseEntity<?> importEntries(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String listId,
            @RequestBody(required = false) Map<String, Object> request) {
        authorizationService.require(
                context, Permission.LIST_WRITE, context.tenantId(), context.regionId());
        String normalizedListId = normalizeListId(listId);
        if (normalizedListId == null) {
            return invalid(context, "listId", "listId 长度必须在 1 到 128 之间");
        }
        if (request == null || request.isEmpty()) {
            return invalid(context, "request", "请求正文不能为空");
        }
        Map<String, Object> result = dataPlaneClient.importListEntries(
                context, context.tenantId(), context.regionId(), normalizedListId, request);
        audit(context, "list.entries.import", "list:" + normalizedListId,
                "format=" + stringValue(result.get("format"))
                        + ";mode=" + stringValue(result.get("mode"))
                        + ";total=" + stringValue(result.get("total"))
                        + ";created=" + stringValue(result.get("created"))
                        + ";updated=" + stringValue(result.get("updated"))
                        + ";skipped=" + stringValue(result.get("skipped"))
                        + ";failed=" + stringValue(result.get("failed")));
        return ResponseEntity.ok(result);
    }

    @PostMapping("/api/v1/lists/{listId}/entries:unblock")
    public ResponseEntity<?> unblockEntry(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String listId,
            @RequestBody(required = false) Map<String, Object> request) {
        authorizationService.require(
                context, Permission.LIST_WRITE, context.tenantId(), context.regionId());
        String normalizedListId = normalizeListId(listId);
        if (normalizedListId == null) {
            return invalid(context, "listId", "listId 长度必须在 1 到 128 之间");
        }
        if (request == null || request.isEmpty()) {
            return invalid(context, "request", "请求正文不能为空");
        }
        Map<String, Object> result = dataPlaneClient.unblockListEntry(
                context, context.tenantId(), context.regionId(), normalizedListId, request);
        audit(context, "list.entry.unblock", "list:" + normalizedListId,
                "entryId=" + stringValue(result.get("entryId"))
                        + ";updated=" + stringValue(result.get("updated"))
                        + ";state=" + stringValue(result.get("state")));
        return ResponseEntity.ok(result);
    }

    @PostMapping("/api/v1/lists/{listId}/entries:revoke")
    public ResponseEntity<?> revokeEntries(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String listId,
            @RequestBody(required = false) Map<String, Object> request) {
        authorizationService.require(
                context, Permission.LIST_WRITE, context.tenantId(), context.regionId());
        String normalizedListId = normalizeListId(listId);
        if (normalizedListId == null) {
            return invalid(context, "listId", "listId 长度必须在 1 到 128 之间");
        }
        if (request == null || request.isEmpty()) {
            return invalid(context, "request", "请求正文不能为空");
        }
        Map<String, Object> result = dataPlaneClient.revokeListEntries(
                context, context.tenantId(), context.regionId(), normalizedListId, request);
        audit(context, "list.entries.revoke", "list:" + normalizedListId,
                "mode=" + stringValue(result.get("mode"))
                        + ";requested=" + stringValue(result.get("requested"))
                        + ";revoked=" + stringValue(result.get("revoked"))
                        + ";version=" + stringValue(result.get("version")));
        return ResponseEntity.ok(result);
    }

    @PostMapping("/api/v1/lists/{listId}/dek:rotate")
    public ResponseEntity<?> rotateDek(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String listId) {
        authorizationService.require(
                context, Permission.LIST_WRITE, context.tenantId(), context.regionId());
        String normalizedListId = normalizeListId(listId);
        if (normalizedListId == null) {
            return invalid(context, "listId", "listId 长度必须在 1 到 128 之间");
        }
        Map<String, Object> result = dataPlaneClient.rotateListDek(
                context, context.tenantId(), context.regionId(), normalizedListId);
        audit(context, "list.dek.rotate", "list:" + normalizedListId,
                "dekVersion=" + stringValue(result.get("dekVersion"))
                        + ";listVersion=" + stringValue(result.get("listVersion"))
                        + ";regions=" + result.get("regions"));
        return ResponseEntity.ok(result);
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

    private static String normalizeListId(String listId) {
        String normalized = listId == null ? "" : listId.trim();
        if (normalized.isEmpty()
                || normalized.length() > 128
                || normalized.contains("/")
                || normalized.contains(" ")) {
            return null;
        }
        return normalized;
    }

    private static String stringValue(Object value) {
        return value == null ? "" : String.valueOf(value);
    }

    private static ResponseEntity<ApiError> invalid(
            TenantContext context, String field, String reason) {
        return ResponseEntity.status(422)
                .body(new ApiError(
                        "VAL_422",
                        "请求参数或正文校验失败",
                        List.of(new ApiError.Detail(field, reason)),
                        context.requestId(),
                        false));
    }
}
