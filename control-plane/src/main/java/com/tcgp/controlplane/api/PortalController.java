package com.tcgp.controlplane.api;

import com.tcgp.controlplane.portal.PortalConfigService;
import com.tcgp.controlplane.portal.PortalModels.PortalConfig;
import com.tcgp.controlplane.portal.PortalModels.PortalConfigUpdateRequest;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RestController;

/**
 * M4-05 门户品牌/主题/文案配置接口（FR-POR-02/03、系统设计 §5.12）：
 * 读取当前租户/区域门户配置需 config:read；更新与重置需 config:write（仅 ADMIN）并写审计。
 */
@RestController
public class PortalController {

    private final AuthorizationService authorizationService;
    private final PortalConfigService portalConfigService;

    public PortalController(
            AuthorizationService authorizationService,
            PortalConfigService portalConfigService) {
        this.authorizationService = authorizationService;
        this.portalConfigService = portalConfigService;
    }

    @GetMapping("/api/v1/portal/config")
    public PortalConfig getConfig(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.CONFIG_READ, context.tenantId(), context.regionId());
        return portalConfigService.get(context);
    }

    @PostMapping("/api/v1/portal/config")
    public ResponseEntity<PortalConfig> updateConfig(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody(required = false) PortalConfigUpdateRequest request) {
        authorizationService.require(
                context, Permission.CONFIG_WRITE, context.tenantId(), context.regionId());
        return ResponseEntity.ok(portalConfigService.update(context, request));
    }

    @PostMapping("/api/v1/portal/config:reset")
    public PortalConfig resetConfig(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey) {
        authorizationService.require(
                context, Permission.CONFIG_WRITE, context.tenantId(), context.regionId());
        return portalConfigService.reset(context);
    }
}
