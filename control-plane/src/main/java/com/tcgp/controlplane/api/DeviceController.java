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
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;
import java.util.regex.Pattern;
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
 * 门户设备列表与身份合并/拆分 BFF 接口（FR-IDN-01、系统设计 §5.3/§6.2）。
 *
 * <p>列表不返回主机名/IP 明文，L3 明文由授权接口另行提供并写审计；
 * 人工合并/拆分需 {@code device:write}，写 {@code device.merge/device.split} 审计。
 */
@RestController
@RequestMapping("/api/v1/devices")
@Validated
public class DeviceController {

    private static final Pattern DEVICE_HASH_PATTERN = Pattern.compile("^[0-9a-f]{64}$");

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public DeviceController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
    }

    @GetMapping("/{deviceIdHash}/identities")
    public ResponseEntity<Map<String, Object>> listIdentities(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String deviceIdHash) {
        authorizationService.require(
                context, Permission.DEVICE_READ, context.tenantId(), context.regionId());
        String target = normalizedHash(deviceIdHash, "deviceIdHash");
        return ResponseEntity.ok(dataPlaneClient.listDeviceIdentities(
                context, context.tenantId(), context.regionId(), target));
    }

    @GetMapping("/{deviceIdHash}/merges")
    public ResponseEntity<Map<String, Object>> listMerges(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String deviceIdHash) {
        authorizationService.require(
                context, Permission.DEVICE_READ, context.tenantId(), context.regionId());
        String target = normalizedHash(deviceIdHash, "deviceIdHash");
        return ResponseEntity.ok(dataPlaneClient.listDeviceMerges(
                context, context.tenantId(), context.regionId(), target));
    }

    @PostMapping("/{deviceIdHash}/merge")
    public ResponseEntity<Map<String, Object>> merge(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String deviceIdHash,
            @RequestBody(required = false) DeviceIdentityChangeRequest request) {
        authorizationService.require(
                context, Permission.DEVICE_WRITE, context.tenantId(), context.regionId());
        String target = normalizedHash(deviceIdHash, "deviceIdHash");
        if (request == null) {
            throw new IllegalArgumentException("请求正文不能为空");
        }
        String source = normalizedHash(request.sourceDeviceIdHash(), "sourceDeviceIdHash");
        if (target.equals(source)) {
            throw new IllegalArgumentException("目标设备与来源设备不能相同");
        }
        String reason = normalizedReason(request.reason());
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("sourceDeviceIdHash", source);
        if (reason != null) {
            body.put("reason", reason);
        }
        Map<String, Object> result = dataPlaneClient.mergeDevice(
                context, context.tenantId(), context.regionId(), target, body);
        audit(context, "device.merge", "device:" + target,
                "source=" + source
                        + ";mergeId=" + text(result.get("mergeId"))
                        + ";targetHash=" + text(result.get("targetDeviceIdHash"))
                        + ";sourceHash=" + text(result.get("sourceDeviceIdHash"))
                        + ";movedHistory=" + text(result.get("movedHistoryCount"))
                        + ";movedResults=" + text(result.get("movedResultCount"))
                        + ";reason=" + (reason == null ? "" : reason));
        return ResponseEntity.ok(result);
    }

    @PostMapping("/{deviceIdHash}/split")
    public ResponseEntity<Map<String, Object>> split(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String deviceIdHash,
            @RequestBody(required = false) DeviceIdentityChangeRequest request) {
        authorizationService.require(
                context, Permission.DEVICE_WRITE, context.tenantId(), context.regionId());
        String target = normalizedHash(deviceIdHash, "deviceIdHash");
        if (request == null) {
            throw new IllegalArgumentException("请求正文不能为空");
        }
        String source = request.sourceDeviceIdHash() == null
                || request.sourceDeviceIdHash().isBlank()
                ? null
                : normalizedHash(request.sourceDeviceIdHash(), "sourceDeviceIdHash");
        String mergeId = request.mergeId() == null || request.mergeId().isBlank()
                ? null
                : normalizedMergeId(request.mergeId());
        if (source == null && mergeId == null) {
            throw new IllegalArgumentException("拆分必须提供 sourceDeviceIdHash 或 mergeId");
        }
        String reason = normalizedReason(request.reason());
        Map<String, Object> body = new LinkedHashMap<>();
        if (source != null) {
            body.put("sourceDeviceIdHash", source);
        }
        if (mergeId != null) {
            body.put("mergeId", mergeId);
        }
        if (reason != null) {
            body.put("reason", reason);
        }
        Map<String, Object> result = dataPlaneClient.splitDevice(
                context, context.tenantId(), context.regionId(), target, body);
        audit(context, "device.split", "device:" + target,
                "mergeId=" + text(result.get("mergeId"))
                        + ";source=" + text(result.get("sourceDeviceIdHash"))
                        + ";targetHash=" + text(result.get("targetDeviceIdHash"))
                        + ";movedHistory=" + text(result.get("movedHistoryCount"))
                        + ";movedResults=" + text(result.get("movedResultCount"))
                        + ";reason=" + (reason == null ? "" : reason));
        return ResponseEntity.ok(result);
    }

    private static String normalizedHash(String value, String field) {
        String trimmed = value == null ? "" : value.trim().toLowerCase(Locale.ROOT);
        if (!DEVICE_HASH_PATTERN.matcher(trimmed).matches()) {
            throw new IllegalArgumentException(field + " 必须为 64 位十六进制");
        }
        return trimmed;
    }

    private static String normalizedMergeId(String value) {
        String trimmed = value.trim();
        try {
            UUID.fromString(trimmed);
        } catch (IllegalArgumentException ex) {
            throw new IllegalArgumentException("mergeId 必须为 UUID");
        }
        return trimmed;
    }

    private static String normalizedReason(String value) {
        if (value == null) {
            return null;
        }
        String trimmed = value.trim();
        if (trimmed.isEmpty()) {
            return null;
        }
        if (trimmed.length() > 512) {
            throw new IllegalArgumentException("reason 不能超过 512 字符");
        }
        return trimmed;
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

    /** 设备人工合并/拆分请求：merge 需 sourceDeviceIdHash；split 需 mergeId 或 sourceDeviceIdHash。 */
    public record DeviceIdentityChangeRequest(
            String sourceDeviceIdHash, String mergeId, String reason) {}

    @GetMapping
    public DeviceListResponse list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(required = false) UUID tenantId,
            @RequestParam(required = false) UUID regionId,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) String status,
            @RequestParam(required = false) String keyword,
            @RequestParam(required = false) String deviceGroup) {
        UUID targetTenantId = tenantId != null ? tenantId : context.tenantId();
        UUID targetRegionId = regionId != null ? regionId : context.regionId();
        String normalizedGroup = authorizationService.normalizeDeviceGroupFilter(deviceGroup);
        authorizationService.require(
                context, Permission.DEVICE_READ, targetTenantId, targetRegionId, normalizedGroup);
        DataPlaneClient.DataPlanePage<DataPlaneClient.DeviceSummary> result = normalizedGroup == null
                ? dataPlaneClient.listDevices(
                        context, targetTenantId, targetRegionId, page, pageSize, status, keyword)
                : dataPlaneClient.listDevices(
                        context,
                        targetTenantId,
                        targetRegionId,
                        page,
                        pageSize,
                        status,
                        keyword,
                        normalizedGroup);
        return new DeviceListResponse(
                targetTenantId,
                targetRegionId,
                result.items(),
                result.page(),
                result.pageSize(),
                result.total(),
                false,
                List.of());
    }

    public record DeviceListResponse(
            UUID tenantId,
            UUID regionId,
            List<DataPlaneClient.DeviceSummary> items,
            int page,
            int pageSize,
            long total,
            boolean partial,
            List<String> failedRegions) {}
}
