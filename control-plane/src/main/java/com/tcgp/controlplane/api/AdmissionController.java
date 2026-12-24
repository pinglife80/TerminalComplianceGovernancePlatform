package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.bff.DataPlaneClient.AdmissionEventResult;
import com.tcgp.controlplane.bff.DataPlaneClient.AdmissionRestoreResult;
import com.tcgp.controlplane.bff.DataPlaneClient.AdmissionSessionView;
import com.tcgp.controlplane.bff.DataPlaneClient.AdmissionStatus;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.regex.Pattern;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RestController;

/**
 * 准入联动 BFF（M3-06、FR-ENF-06）：代理区域数据面 802.1X/MAB/Portal 事件、
 * RADIUS CoA/DHCP 强制回读与恢复路径；沿用 enforcement:read/execute 权限、
 * 租户/区域范围校验与控制面审计，不新增跨域入口。
 */
@RestController
@Validated
public class AdmissionController {

    private static final Pattern HEX64 = Pattern.compile("^[0-9a-fA-F]{64}$");
    private static final Set<String> METHODS = Set.of("DOT1X", "MAB", "PORTAL");

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public AdmissionController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
    }

    @GetMapping("/api/v1/admission/status")
    public ResponseEntity<AdmissionStatus> status(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.ENFORCEMENT_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(dataPlaneClient.getAdmissionStatus(
                context, context.tenantId(), context.regionId()));
    }

    @GetMapping("/api/v1/admission/sessions/{deviceIdHash}")
    public ResponseEntity<AdmissionSessionView> session(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String deviceIdHash) {
        authorizationService.require(
                context, Permission.ENFORCEMENT_READ, context.tenantId(), context.regionId());
        String normalized = normalizeDeviceHash(deviceIdHash);
        AdmissionSessionView view = dataPlaneClient.getAdmissionSession(
                context, context.tenantId(), context.regionId(), normalized);
        audit(context, "admission.session.view", "device:" + normalized,
                "state=" + view.state()
                        + ";vlan=" + view.vlan()
                        + ";dhcpBlocked=" + (view.dhcpLease() != null && view.dhcpLease().blocked())
                        + ";readbackVerified=" + view.readbackVerified(),
                "ALLOW",
                "");
        return ResponseEntity.ok(view);
    }

    @PostMapping("/api/v1/admission/sessions/{deviceIdHash}:restore")
    public ResponseEntity<AdmissionRestoreResult> restore(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String deviceIdHash) {
        authorizationService.require(
                context, Permission.ENFORCEMENT_EXECUTE, context.tenantId(), context.regionId());
        String normalized = normalizeDeviceHash(deviceIdHash);
        AdmissionRestoreResult result = dataPlaneClient.restoreAdmissionSession(
                context, context.tenantId(), context.regionId(), normalized);
        audit(context, "admission.session.restore", "device:" + normalized,
                "restored=" + result.restored()
                        + ";changed=" + result.changed()
                        + ";state=" + (result.session() == null ? "" : result.session().state())
                        + ";vlan=" + (result.session() == null ? "" : result.session().vlan())
                        + ";dhcpBlocked=" + (result.session() != null
                                && result.session().dhcpLease() != null
                                && result.session().dhcpLease().blocked()),
                "ALLOW",
                "");
        return ResponseEntity.ok(result);
    }

    @PostMapping("/api/v1/admission/events")
    public ResponseEntity<AdmissionEventResult> ingestEvent(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) AdmissionEventRequest request) {
        authorizationService.require(
                context, Permission.ENFORCEMENT_EXECUTE, context.tenantId(), context.regionId());
        if (request == null) {
            throw new IllegalArgumentException("请求正文不能为空");
        }
        String eventId = trim(request.eventId());
        if (eventId.isEmpty() || eventId.length() > 128) {
            throw new IllegalArgumentException("eventId 长度必须在 1 到 128 之间");
        }
        String method = trim(request.method()).toUpperCase(Locale.ROOT);
        if (!METHODS.contains(method)) {
            throw new IllegalArgumentException("method 必须为 DOT1X/MAB/PORTAL");
        }
        String deviceIdHash = normalizeDeviceHash(request.deviceIdHash());
        String nasId = trim(request.nasId());
        if (nasId.length() > 64) {
            throw new IllegalArgumentException("nasId 长度不能超过 64");
        }
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("eventId", eventId);
        body.put("method", method);
        body.put("deviceIdHash", deviceIdHash);
        if (!nasId.isEmpty()) {
            body.put("nasId", nasId);
        }
        AdmissionEventResult result = dataPlaneClient.ingestAdmissionEvent(
                context, context.tenantId(), context.regionId(), body);
        AuditSinkResult state = new AuditSinkResult(result);
        audit(context, "admission.event.ingest", "device:" + deviceIdHash,
                "eventId=" + eventId
                        + ";method=" + method
                        + ";replayed=" + result.replayed()
                        + ";state=" + state.state()
                        + ";vlan=" + state.vlan()
                        + ";dhcpBlocked=" + state.dhcpBlocked(),
                result.accepted() ? "ALLOW" : "DENY",
                result.reason() == null ? "" : result.reason());
        return ResponseEntity.ok(result);
    }

    private static String normalizeDeviceHash(String raw) {
        String value = trim(raw);
        if (!HEX64.matcher(value).matches()) {
            throw new IllegalArgumentException("deviceIdHash 必须为 64 位十六进制");
        }
        return value;
    }

    private void audit(
            TenantContext context,
            String action,
            String resource,
            String afterState,
            String decision,
            String reason) {
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                resource,
                null,
                afterState,
                decision,
                reason,
                context.requestId(),
                context.userAgent(),
                Instant.now()));
    }

    private static String trim(String value) {
        return value == null ? "" : value.trim();
    }

    private record AuditSinkResult(String state, String vlan, boolean dhcpBlocked) {
        AuditSinkResult(AdmissionEventResult result) {
            this(
                    result.session() == null ? "" : result.session().state(),
                    result.session() == null ? "" : result.session().vlan(),
                    result.session() != null
                            && result.session().dhcpLease() != null
                            && result.session().dhcpLease().blocked());
        }
    }

    /** 准入事件上报请求体；不含 MAC/IP/主机名等 L3 明文。 */
    public record AdmissionEventRequest(
            String eventId, String method, String deviceIdHash, String nasId) {}
}
