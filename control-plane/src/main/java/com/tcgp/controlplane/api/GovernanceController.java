package com.tcgp.controlplane.api;

import com.tcgp.controlplane.governance.RegionUpdateRequest;
import com.tcgp.controlplane.governance.RegionView;
import com.tcgp.controlplane.governance.TenantCreateRequest;
import com.tcgp.controlplane.governance.TenantPage;
import com.tcgp.controlplane.governance.TenantRegionService;
import com.tcgp.controlplane.governance.TenantView;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 租户与区域治理接口（FR-GOV-01、系统设计 §5.11/§6.2）：
 * 当前租户治理视图与初始化、当前区域时区/数据留存/跨境策略/启停更新；
 * 读需 tenant:read/region:read，写需 tenant:write/region:write（仅 ADMIN），跨租户/跨区域拒绝并审计。
 */
@RestController
@Validated
public class GovernanceController {

    private final AuthorizationService authorizationService;
    private final TenantRegionService tenantRegionService;

    public GovernanceController(
            AuthorizationService authorizationService, TenantRegionService tenantRegionService) {
        this.authorizationService = authorizationService;
        this.tenantRegionService = tenantRegionService;
    }

    @GetMapping("/api/v1/tenants")
    public TenantPage listTenants(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize) {
        authorizationService.require(
                context, Permission.TENANT_READ, context.tenantId(), context.regionId());
        return tenantRegionService.listTenants(context, page, pageSize);
    }

    @PostMapping("/api/v1/tenants")
    public ResponseEntity<TenantView> createTenant(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) TenantCreateRequest request) {
        authorizationService.require(
                context, Permission.TENANT_WRITE, context.tenantId(), context.regionId());
        return ResponseEntity.status(HttpStatus.CREATED)
                .body(tenantRegionService.createTenant(context, request));
    }

    @GetMapping("/api/v1/regions/{regionId}")
    public RegionView getRegion(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable UUID regionId) {
        authorizationService.require(
                context, Permission.REGION_READ, context.tenantId(), regionId);
        return tenantRegionService.getRegion(context, regionId);
    }

    @PatchMapping("/api/v1/regions/{regionId}")
    public RegionView updateRegion(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable UUID regionId,
            @RequestBody(required = false) RegionUpdateRequest request) {
        authorizationService.require(
                context, Permission.REGION_WRITE, context.tenantId(), regionId);
        return tenantRegionService.updateRegion(context, regionId, request);
    }
}
