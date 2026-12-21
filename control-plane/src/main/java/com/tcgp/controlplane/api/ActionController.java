package com.tcgp.controlplane.api;

import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import java.util.UUID;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 门户处置指令列表 BFF 接口，聚合区域数据面的处置状态。
 */
@RestController
@RequestMapping("/api/v1/actions")
@Validated
public class ActionController {

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;

    public ActionController(
            AuthorizationService authorizationService, DataPlaneClient dataPlaneClient) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
    }

    @GetMapping
    public PageResponse<DataPlaneClient.ActionItem> list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(required = false) UUID tenantId,
            @RequestParam(required = false) UUID regionId,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) String state) {
        UUID targetTenantId = tenantId != null ? tenantId : context.tenantId();
        UUID targetRegionId = regionId != null ? regionId : context.regionId();
        authorizationService.require(
                context, Permission.ENFORCEMENT_READ, targetTenantId, targetRegionId);
        return PageResponse.from(dataPlaneClient.listActions(
                context, targetTenantId, targetRegionId, page, pageSize, state));
    }
}
