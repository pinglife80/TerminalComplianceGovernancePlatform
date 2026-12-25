package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.regex.Pattern;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 设备配置快照、差异比对与一键恢复 BFF 接口（FR-ENF-07、系统设计 §5.7）。
 *
 * <p>读取需 {@code enforcement:read}，抓取与恢复需 {@code enforcement:execute}；
 * 写操作记录 {@code device.config_snapshot.create/restore} 审计。
 */
@RestController
@RequestMapping("/api/v1/devices/{deviceIdHash}/config-snapshots")
@Validated
public class DeviceConfigSnapshotController {

    private static final Pattern DEVICE_HASH_PATTERN = Pattern.compile("^[0-9a-f]{64}$");
    private static final Pattern SNAPSHOT_ID_PATTERN = Pattern.compile("^snap-[0-9a-f]{16}$");

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public DeviceConfigSnapshotController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
    }

    @GetMapping
    public ResponseEntity<?> list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String deviceIdHash) {
        authorizationService.require(
                context, Permission.ENFORCEMENT_READ, context.tenantId(), context.regionId());
        String deviceHash = normalizedHash(deviceIdHash);
        if (deviceHash == null) {
            return invalid(context, "deviceIdHash", "deviceIdHash 必须为 64 位小写十六进制");
        }
        return ResponseEntity.ok(dataPlaneClient.listDeviceConfigSnapshots(
                context, context.tenantId(), context.regionId(), deviceHash));
    }

    @PostMapping
    public ResponseEntity<?> capture(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String deviceIdHash,
            @RequestBody(required = false) DeviceConfigSnapshotCreateRequest request) {
        authorizationService.require(
                context, Permission.ENFORCEMENT_EXECUTE, context.tenantId(), context.regionId());
        String deviceHash = normalizedHash(deviceIdHash);
        if (deviceHash == null) {
            return invalid(context, "deviceIdHash", "deviceIdHash 必须为 64 位小写十六进制");
        }
        String label = request == null ? null : trimToNull(request.label());
        String reason = request == null ? null : trimToNull(request.reason());
        if (label != null && label.length() > 128) {
            return invalid(context, "label", "label 不能超过 128 字符");
        }
        if (reason != null && reason.length() > 512) {
            return invalid(context, "reason", "reason 不能超过 512 字符");
        }
        Map<String, Object> body = new LinkedHashMap<>();
        if (label != null) {
            body.put("label", label);
        }
        if (reason != null) {
            body.put("reason", reason);
        }
        Map<String, Object> result = dataPlaneClient.createDeviceConfigSnapshot(
                context, context.tenantId(), context.regionId(), deviceHash, body);
        audit(context, "device.config_snapshot.create", "device:" + deviceHash,
                "snapshotId=" + text(result.get("snapshotId"))
                        + ";source=" + text(result.get("source"))
                        + ";checksum=" + text(result.get("checksum"))
                        + ";entryCount=" + text(result.get("entryCount"))
                        + ";reason=" + (reason == null ? "" : reason));
        return ResponseEntity.status(HttpStatus.CREATED).body(result);
    }

    @GetMapping("/{snapshotId}/diff")
    public ResponseEntity<?> diff(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String deviceIdHash,
            @PathVariable String snapshotId,
            @RequestParam(required = false) String against) {
        authorizationService.require(
                context, Permission.ENFORCEMENT_READ, context.tenantId(), context.regionId());
        String deviceHash = normalizedHash(deviceIdHash);
        if (deviceHash == null) {
            return invalid(context, "deviceIdHash", "deviceIdHash 必须为 64 位小写十六进制");
        }
        String snapshot = normalizedSnapshotId(snapshotId);
        if (snapshot == null) {
            return invalid(context, "snapshotId", "snapshotId 必须为 snap- 前缀的 16 位小写十六进制");
        }
        String target = against == null ? "current" : against.trim();
        if (target.isEmpty()) {
            target = "current";
        }
        if (!"current".equals(target) && normalizedSnapshotId(target) == null) {
            return invalid(context, "against", "against 必须为 current 或合法 snapshotId");
        }
        return ResponseEntity.ok(dataPlaneClient.diffDeviceConfigSnapshot(
                context, context.tenantId(), context.regionId(), deviceHash, snapshot, target));
    }

    @PostMapping("/{snapshotId}/restore")
    public ResponseEntity<?> restore(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String deviceIdHash,
            @PathVariable String snapshotId,
            @RequestBody(required = false) DeviceConfigSnapshotRestoreRequest request) {
        authorizationService.require(
                context, Permission.ENFORCEMENT_EXECUTE, context.tenantId(), context.regionId());
        String deviceHash = normalizedHash(deviceIdHash);
        if (deviceHash == null) {
            return invalid(context, "deviceIdHash", "deviceIdHash 必须为 64 位小写十六进制");
        }
        String snapshot = normalizedSnapshotId(snapshotId);
        if (snapshot == null) {
            return invalid(context, "snapshotId", "snapshotId 必须为 snap- 前缀的 16 位小写十六进制");
        }
        String reason = request == null ? null : trimToNull(request.reason());
        if (reason != null && reason.length() > 512) {
            return invalid(context, "reason", "reason 不能超过 512 字符");
        }
        Map<String, Object> body = new LinkedHashMap<>();
        if (reason != null) {
            body.put("reason", reason);
        }
        Map<String, Object> result = dataPlaneClient.restoreDeviceConfigSnapshot(
                context, context.tenantId(), context.regionId(), deviceHash, snapshot, body);
        audit(context, "device.config_snapshot.restore", "device:" + deviceHash,
                "snapshotId=" + text(result.get("snapshotId"))
                        + ";preRestoreSnapshotId=" + text(result.get("preRestoreSnapshotId"))
                        + ";verified=" + text(result.get("verified"))
                        + ";checksum=" + text(result.get("checksum"))
                        + ";reason=" + (reason == null ? "" : reason));
        return ResponseEntity.ok(result);
    }

    private static String normalizedHash(String value) {
        String trimmed = value == null ? "" : value.trim().toLowerCase(Locale.ROOT);
        return DEVICE_HASH_PATTERN.matcher(trimmed).matches() ? trimmed : null;
    }

    private static String normalizedSnapshotId(String value) {
        String trimmed = value == null ? "" : value.trim().toLowerCase(Locale.ROOT);
        return SNAPSHOT_ID_PATTERN.matcher(trimmed).matches() ? trimmed : null;
    }

    private static String trimToNull(String value) {
        if (value == null) {
            return null;
        }
        String trimmed = value.trim();
        return trimmed.isEmpty() ? null : trimmed;
    }

    private static String text(Object value) {
        return value == null ? "" : String.valueOf(value);
    }

    private void audit(
            TenantContext context, String action, String resource, String afterState) {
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

    public record DeviceConfigSnapshotCreateRequest(String label, String reason) {}

    public record DeviceConfigSnapshotRestoreRequest(String reason) {}
}
