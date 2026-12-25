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
import java.util.Map;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * 区域 IP 池管理与利用率 BFF 接口（FR-IDN-04、系统设计 §5.3）。
 *
 * <p>查询需 {@code device:read}，创建需 {@code device:write} 并写 {@code ip_pool.create} 审计。
 */
@RestController
@RequestMapping("/api/v1/ip-pools")
@Validated
public class IPPoolController {

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public IPPoolController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
    }

    @GetMapping
    public ResponseEntity<?> list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.DEVICE_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(dataPlaneClient.listIPPools(
                context, context.tenantId(), context.regionId()));
    }

    @PostMapping
    public ResponseEntity<?> create(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) IPPoolCreateRequest request) {
        authorizationService.require(
                context, Permission.DEVICE_WRITE, context.tenantId(), context.regionId());
        if (request == null) {
            return invalid(context, "request", "请求正文不能为空");
        }
        String name = trimToNull(request.name());
        if (name == null || name.codePointCount(0, name.length()) > 128) {
            return invalid(context, "name", "name 必填且不能超过 128 字符");
        }
        String cidr = trimToNull(request.cidr());
        if (cidr == null || cidr.codePointCount(0, cidr.length()) > 64) {
            return invalid(context, "cidr", "cidr 必填且不能超过 64 字符");
        }
        if (!isValidIPv4CIDR(cidr)) {
            return invalid(context, "cidr", "cidr 必须为 IPv4 CIDR（前缀 /8 到 /32）");
        }
        String vlan = trimToNull(request.vlan());
        if (vlan != null) {
            int parsed;
            try {
                parsed = Integer.parseInt(vlan);
            } catch (NumberFormatException ex) {
                return invalid(context, "vlan", "vlan 必须为 1-4094 的整数");
            }
            if (parsed < 1 || parsed > 4094) {
                return invalid(context, "vlan", "vlan 必须为 1-4094 的整数");
            }
            vlan = Integer.toString(parsed);
        }
        String description = trimToNull(request.description());
        if (description != null && description.codePointCount(0, description.length()) > 256) {
            return invalid(context, "description", "description 不能超过 256 字符");
        }
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("name", name);
        body.put("cidr", cidr);
        if (vlan != null) {
            body.put("vlan", vlan);
        }
        if (description != null) {
            body.put("description", description);
        }
        Map<String, Object> result = dataPlaneClient.createIPPool(
                context, context.tenantId(), context.regionId(), body);
        String poolId = text(result.get("poolId"));
        audit(context, "ip_pool.create", "ip-pool:" + poolId,
                "poolId=" + poolId
                        + ";name=" + text(result.get("name"))
                        + ";cidr=" + text(result.get("cidr"))
                        + ";vlan=" + text(result.get("vlan"))
                        + ";totalAddresses=" + text(result.get("totalAddresses"))
                        + ";usedAddresses=" + text(result.get("usedAddresses"))
                        + ";utilization=" + text(result.get("utilization"))
                        + ";description=" + (description == null ? "" : description));
        return ResponseEntity.status(HttpStatus.CREATED).body(result);
    }

    private static boolean isValidIPv4CIDR(String value) {
        String[] parts = value.split("/", -1);
        if (parts.length != 2) {
            return false;
        }
        String[] octets = parts[0].split("\\.", -1);
        if (octets.length != 4) {
            return false;
        }
        for (String octet : octets) {
            if (octet.isEmpty() || octet.length() > 3) {
                return false;
            }
            for (int index = 0; index < octet.length(); index++) {
                if (!Character.isDigit(octet.charAt(index))) {
                    return false;
                }
            }
            int number;
            try {
                number = Integer.parseInt(octet);
            } catch (NumberFormatException ex) {
                return false;
            }
            if (number < 0 || number > 255) {
                return false;
            }
        }
        String prefix = parts[1];
        if (prefix.isEmpty() || prefix.length() > 2) {
            return false;
        }
        for (int index = 0; index < prefix.length(); index++) {
            if (!Character.isDigit(prefix.charAt(index))) {
                return false;
            }
        }
        int prefixLength;
        try {
            prefixLength = Integer.parseInt(prefix);
        } catch (NumberFormatException ex) {
            return false;
        }
        return prefixLength >= 8 && prefixLength <= 32;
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

    public record IPPoolCreateRequest(
            String name, String cidr, String vlan, String description) {}
}
