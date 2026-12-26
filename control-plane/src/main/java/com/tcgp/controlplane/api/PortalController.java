package com.tcgp.controlplane.api;

import com.tcgp.controlplane.portal.PortalConfigService;
import com.tcgp.controlplane.portal.PortalModels.PortalConfig;
import com.tcgp.controlplane.portal.PortalModels.PortalConfigPreview;
import com.tcgp.controlplane.portal.PortalModels.PortalConfigUpdateRequest;
import com.tcgp.controlplane.portal.PortalModels.PortalConfigVersion;
import com.tcgp.controlplane.portal.PortalModels.PortalRollbackRequest;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.util.List;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RestController;

/**
 * M4-05/G-13 门户品牌/主题/文案/通知模板/术语表配置与版本流接口（FR-POR-02/03、系统设计 §5.12）：
 * 读取当前配置/版本历史/预览候选与写操作；读取需 config:read，更新/草稿/预览/发布/回滚需 config:write（仅 ADMIN）
 * 并写 portal.config.* 审计；写请求由 IdempotencyFilter 要求 Idempotency-Key 并重放首次结果。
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

    @GetMapping("/api/v1/portal/config/versions")
    public List<PortalConfigVersion> listVersions(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.CONFIG_READ, context.tenantId(), context.regionId());
        return portalConfigService.listVersions(context);
    }

    @GetMapping("/api/v1/portal/config/versions/{version}")
    public PortalConfigVersion getVersion(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable int version) {
        authorizationService.require(
                context, Permission.CONFIG_READ, context.tenantId(), context.regionId());
        return portalConfigService.getVersion(context, version);
    }

    @PostMapping("/api/v1/portal/config:draft")
    public ResponseEntity<PortalConfigVersion> saveDraft(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody(required = false) PortalConfigUpdateRequest request) {
        authorizationService.require(
                context, Permission.CONFIG_WRITE, context.tenantId(), context.regionId());
        return ResponseEntity.ok(portalConfigService.saveDraft(context, request));
    }

    @PostMapping("/api/v1/portal/config:preview")
    public PortalConfigPreview previewConfig(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody(required = false) PortalConfigUpdateRequest request) {
        authorizationService.require(
                context, Permission.CONFIG_WRITE, context.tenantId(), context.regionId());
        return portalConfigService.preview(context, request);
    }

    @PostMapping("/api/v1/portal/config/versions/{version}:publish")
    public PortalConfig publishDraft(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable int version,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey) {
        authorizationService.require(
                context, Permission.CONFIG_WRITE, context.tenantId(), context.regionId());
        return portalConfigService.publishDraft(context, version);
    }

    @PostMapping("/api/v1/portal/config:rollback")
    public PortalConfig rollbackConfig(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody(required = false) PortalRollbackRequest request) {
        authorizationService.require(
                context, Permission.CONFIG_WRITE, context.tenantId(), context.regionId());
        return portalConfigService.rollback(context, request);
    }
}
