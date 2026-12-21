package com.tcgp.controlplane.api;

import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.util.UUID;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 门户检测结果列表 BFF 接口。当前沿用 {@code device:read} 作为页面读取权限，
 * 待权限模型拆分后再引入独立的检测结果读取权限。
 */
@RestController
@RequestMapping("/api/v1/compliance-results")
public class ComplianceResultController {

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;

    public ComplianceResultController(
            AuthorizationService authorizationService, DataPlaneClient dataPlaneClient) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
    }

    @GetMapping
    public PageResponse<DataPlaneClient.ComplianceResult> list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(required = false) UUID tenantId,
            @RequestParam(required = false) UUID regionId,
            @RequestParam(defaultValue = "1") int page,
            @RequestParam(defaultValue = "20") int pageSize,
            @RequestParam(required = false) String verdict,
            @RequestParam(required = false) String riskLevel) {
        UUID targetTenantId = tenantId != null ? tenantId : context.tenantId();
        UUID targetRegionId = regionId != null ? regionId : context.regionId();
        authorizationService.require(context, Permission.DEVICE_READ, targetTenantId, targetRegionId);
        return PageResponse.from(dataPlaneClient.listComplianceResults(
                context, targetTenantId, targetRegionId, page, pageSize, verdict, riskLevel));
    }
}
