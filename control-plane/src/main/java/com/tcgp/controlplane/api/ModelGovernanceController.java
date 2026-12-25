package com.tcgp.controlplane.api;

import com.tcgp.controlplane.model.ModelGovernanceModels.DriftRequest;
import com.tcgp.controlplane.model.ModelGovernanceModels.DriftResult;
import com.tcgp.controlplane.model.ModelGovernanceModels.ModelDetail;
import com.tcgp.controlplane.model.ModelGovernanceModels.ModelPage;
import com.tcgp.controlplane.model.ModelGovernanceModels.PublishRequest;
import com.tcgp.controlplane.model.ModelGovernanceModels.RegisterRequest;
import com.tcgp.controlplane.model.ModelGovernanceModels.RollbackRequest;
import com.tcgp.controlplane.model.ModelGovernanceModels.RoutingView;
import com.tcgp.controlplane.model.ModelGovernanceService;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 行为基线与模型治理接口（FR-AI-02/03/04、系统设计 §5.10/§6.2）：
 * 模型版本注册、按设备组灰度/生产发布、回滚、PSI/KL 漂移记录与路由解析；
 * 读需 model:read，写需 model:write（仅 ADMIN）；按当前租户/区域隔离并写模型审计。
 */
@RestController
@Validated
public class ModelGovernanceController {

    private final AuthorizationService authorizationService;
    private final ModelGovernanceService service;

    public ModelGovernanceController(
            AuthorizationService authorizationService, ModelGovernanceService service) {
        this.authorizationService = authorizationService;
        this.service = service;
    }

    @GetMapping("/api/v1/models")
    public ModelPage listModels(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize) {
        authorizationService.require(context, Permission.MODEL_READ, context.tenantId(), context.regionId());
        return service.listModels(context, page, pageSize);
    }

    @PostMapping("/api/v1/models")
    public ResponseEntity<ModelDetail> registerModel(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody RegisterRequest request) {
        authorizationService.require(context, Permission.MODEL_WRITE, context.tenantId(), context.regionId());
        return ResponseEntity.status(HttpStatus.CREATED)
                .body(service.register(context, request, idempotencyKey));
    }

    @GetMapping("/api/v1/models/{name}")
    public ModelDetail getModel(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String name) {
        authorizationService.require(context, Permission.MODEL_READ, context.tenantId(), context.regionId());
        return service.getModel(context, name);
    }

    @PostMapping("/api/v1/models/{name}:publish")
    public ModelDetail publishModel(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String name,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody PublishRequest request) {
        authorizationService.require(context, Permission.MODEL_WRITE, context.tenantId(), context.regionId());
        return service.publish(context, name, request, idempotencyKey);
    }

    @PostMapping("/api/v1/models/{name}:rollback")
    public ModelDetail rollbackModel(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String name,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody(required = false) RollbackRequest request) {
        authorizationService.require(context, Permission.MODEL_WRITE, context.tenantId(), context.regionId());
        return service.rollback(context, name, request, idempotencyKey);
    }

    @PostMapping("/api/v1/models/{name}:drift")
    public DriftResult recordDrift(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String name,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody DriftRequest request) {
        authorizationService.require(context, Permission.MODEL_WRITE, context.tenantId(), context.regionId());
        return service.recordDrift(context, name, request, idempotencyKey);
    }

    @GetMapping("/api/v1/models/{name}:routing")
    public RoutingView routing(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String name,
            @RequestParam(required = false) String deviceGroup) {
        authorizationService.require(context, Permission.MODEL_READ, context.tenantId(), context.regionId());
        return service.routing(context, name, deviceGroup);
    }
}
