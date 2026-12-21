package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.audit.AuditWriteResult;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.bff.DataPlaneClient.SensitiveValue;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.List;
import java.util.Set;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 设备 L3 明文查看接口，遵循 STD-FE-001 §5.6/§7：
 * 服务端校验 device:sensitive:read 权限，仅返回请求的单个字段，并把查看行为写入审计。
 */
@RestController
public class DeviceSensitiveController {

    private static final Set<String> ALLOWED_FIELDS = Set.of("hostname", "ip", "mac");

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public DeviceSensitiveController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
    }

    @GetMapping("/api/v1/devices/{deviceIdHash}/sensitive")
    public ResponseEntity<?> reveal(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String deviceIdHash,
            @RequestParam(name = "field") String field) {
        authorizationService.require(
                context, Permission.DEVICE_SENSITIVE_READ, context.tenantId(), context.regionId());

        String normalizedField = field == null ? "" : field.trim().toLowerCase();
        if (!ALLOWED_FIELDS.contains(normalizedField)) {
            return ResponseEntity.status(422)
                    .body(new ApiError(
                            "VAL_422",
                            "field 必须为 hostname、ip 或 mac",
                            List.of(new ApiError.Detail("field", "仅支持 hostname、ip 或 mac")),
                            context.requestId(),
                            false));
        }

        SensitiveValue sensitive = dataPlaneClient.getDeviceSensitive(
                context, context.tenantId(), context.regionId(), deviceIdHash, normalizedField);
        Instant revealedAt = Instant.now();
        AuditWriteResult audit = auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                "device.sensitive.reveal",
                "device:" + deviceIdHash,
                "masked",
                "revealed",
                "ALLOW",
                "field=" + normalizedField,
                context.requestId(),
                context.userAgent(),
                revealedAt));
        return ResponseEntity.ok(new SensitiveRevealResponse(
                deviceIdHash,
                normalizedField,
                sensitive.value(),
                audit.persisted(),
                audit.status().name(),
                revealedAt));
    }

    public record SensitiveRevealResponse(
            String deviceIdHash,
            String field,
            String value,
            boolean auditRecorded,
            String auditStatus,
            Instant revealedAt) {}
}
