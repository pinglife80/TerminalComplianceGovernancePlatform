package com.tcgp.controlplane.api;

import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import java.util.List;
import java.util.UUID;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 门户设备列表 BFF 接口，聚合区域数据面设备资产摘要。
 *
 * <p>列表不返回主机名/IP 明文，L3 明文由授权接口另行提供并写审计。
 */
@RestController
@RequestMapping("/api/v1/devices")
@Validated
public class DeviceController {

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;

    public DeviceController(
            AuthorizationService authorizationService, DataPlaneClient dataPlaneClient) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
    }

    @GetMapping
    public DeviceListResponse list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(required = false) UUID tenantId,
            @RequestParam(required = false) UUID regionId,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) String status,
            @RequestParam(required = false) String keyword) {
        UUID targetTenantId = tenantId != null ? tenantId : context.tenantId();
        UUID targetRegionId = regionId != null ? regionId : context.regionId();
        authorizationService.require(context, Permission.DEVICE_READ, targetTenantId, targetRegionId);
        DataPlaneClient.DataPlanePage<DataPlaneClient.DeviceSummary> result =
                dataPlaneClient.listDevices(
                        context, targetTenantId, targetRegionId, page, pageSize, status, keyword);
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
