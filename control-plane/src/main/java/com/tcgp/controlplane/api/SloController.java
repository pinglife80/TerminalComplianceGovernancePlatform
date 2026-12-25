package com.tcgp.controlplane.api;

import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.slo.SloModels.ReleaseFreezeStatus;
import com.tcgp.controlplane.slo.SloModels.SloDashboard;
import com.tcgp.controlplane.slo.SloModels.SloEvaluationResult;
import com.tcgp.controlplane.slo.SloModels.SloFreezeRequest;
import com.tcgp.controlplane.slo.SloService;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RestController;

/**
 * M4-04 SLO 与发布冻结接口（FR-OBS-02、系统设计 §11.3/§12.4）：
 * SLO 看板（指标、错误预算、多窗口燃烧率）、立即评估、发布冻结状态查询与手动冻结/解除；
 * 读需 slo:read，写需 slo:write（仅 ADMIN）；全部写操作写控制面审计。
 */
@RestController
public class SloController {

    private final AuthorizationService authorizationService;
    private final SloService sloService;

    public SloController(AuthorizationService authorizationService, SloService sloService) {
        this.authorizationService = authorizationService;
        this.sloService = sloService;
    }

    @GetMapping("/api/v1/slos")
    public SloDashboard dashboard(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.SLO_READ, context.tenantId(), context.regionId());
        return sloService.dashboard(context);
    }

    @PostMapping("/api/v1/slos:evaluate")
    public SloEvaluationResult evaluate(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey) {
        authorizationService.require(
                context, Permission.SLO_WRITE, context.tenantId(), context.regionId());
        return sloService.evaluate(context);
    }

    @GetMapping("/api/v1/release-freeze")
    public ReleaseFreezeStatus freezeStatus(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.SLO_READ, context.tenantId(), context.regionId());
        return sloService.freezeStatus(context);
    }

    @PostMapping("/api/v1/release-freeze")
    public ReleaseFreezeStatus switchFreeze(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody(required = false) SloFreezeRequest request) {
        authorizationService.require(
                context, Permission.SLO_WRITE, context.tenantId(), context.regionId());
        return sloService.switchFreeze(context, request);
    }
}
