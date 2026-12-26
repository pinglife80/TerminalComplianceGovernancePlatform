package com.tcgp.controlplane.api;

import com.tcgp.controlplane.configversion.ConfigAckRequest;
import com.tcgp.controlplane.configversion.ConfigDiff;
import com.tcgp.controlplane.configversion.ConfigVersion;
import com.tcgp.controlplane.configversion.ConfigVersionCreateRequest;
import com.tcgp.controlplane.configversion.ConfigVersionPage;
import com.tcgp.controlplane.configversion.ConfigVersionService;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 配置版本管理接口（FR-GOV-05、系统设计 §5.11/§6.2）：
 * 列表/创建版本与发布；读需 config:read，写/发布需 config:write（仅 ADMIN），
 * 按当前租户/区域隔离并写 config.create / config.publish 审计。
 */
@RestController
@Validated
public class ConfigVersionController {

    private final AuthorizationService authorizationService;
    private final ConfigVersionService configVersionService;

    public ConfigVersionController(
            AuthorizationService authorizationService, ConfigVersionService configVersionService) {
        this.authorizationService = authorizationService;
        this.configVersionService = configVersionService;
    }

    @GetMapping("/api/v1/configs")
    public ConfigVersionPage listConfigs(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) String type,
            @RequestParam(required = false) String scope,
            @RequestParam(required = false) String status) {
        authorizationService.require(
                context, Permission.CONFIG_READ, context.tenantId(), context.regionId());
        return configVersionService.list(context, page, pageSize, type, scope, status);
    }

    @PostMapping("/api/v1/configs")
    public ResponseEntity<ConfigVersion> createConfig(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) ConfigVersionCreateRequest request) {
        authorizationService.require(
                context, Permission.CONFIG_WRITE, context.tenantId(), context.regionId());
        return ResponseEntity.status(HttpStatus.CREATED)
                .body(configVersionService.create(context, request));
    }

    @PostMapping("/api/v1/configs/{configId}:publish")
    public ConfigVersion publishConfig(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable UUID configId) {
        authorizationService.require(
                context, Permission.CONFIG_WRITE, context.tenantId(), context.regionId());
        return configVersionService.publish(context, configId);
    }

    @PostMapping("/api/v1/configs/{configId}:rollback")
    public ConfigVersion rollbackConfig(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable UUID configId) {
        authorizationService.require(
                context, Permission.CONFIG_WRITE, context.tenantId(), context.regionId());
        return configVersionService.rollback(context, configId);
    }

    @PostMapping("/api/v1/configs:ack")
    public Map<String, Object> ackConfigs(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) ConfigAckRequest request) {
        authorizationService.require(
                context, Permission.CONFIG_WRITE, context.tenantId(), context.regionId());
        int accepted = configVersionService.ack(context, request);
        return Map.of("accepted", accepted);
    }

    @GetMapping("/api/v1/configs:diff")
    public List<ConfigDiff> diffConfigs(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.CONFIG_READ, context.tenantId(), context.regionId());
        return configVersionService.diff(context);
    }
}
