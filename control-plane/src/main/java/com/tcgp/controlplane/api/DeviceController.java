package com.tcgp.controlplane.api;

import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.util.List;
import java.util.UUID;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 设备列表骨架接口，用于演示并验证租户与区域数据域隔离。
 */
@RestController
@RequestMapping("/api/v1/devices")
public class DeviceController {

    private final AuthorizationService authorizationService;

    public DeviceController(AuthorizationService authorizationService) {
        this.authorizationService = authorizationService;
    }

    @GetMapping
    public DeviceListResponse list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(required = false) UUID tenantId,
            @RequestParam(required = false) UUID regionId) {
        UUID targetTenantId = tenantId != null ? tenantId : context.tenantId();
        UUID targetRegionId = regionId != null ? regionId : context.regionId();
        authorizationService.require(context, Permission.DEVICE_READ, targetTenantId, targetRegionId);
        return new DeviceListResponse(targetTenantId, targetRegionId, List.of());
    }

    public record DeviceListResponse(UUID tenantId, UUID regionId, List<DeviceSummary> devices) {
    }

    public record DeviceSummary(UUID deviceId, String hostname, String status) {
    }
}
