package com.tcgp.controlplane.api;

import com.tcgp.controlplane.policy.Policy;
import com.tcgp.controlplane.policy.PolicyAckRequest;
import com.tcgp.controlplane.policy.PolicyBindingRequest;
import com.tcgp.controlplane.policy.PolicyCreateRequest;
import com.tcgp.controlplane.policy.PolicyDiff;
import com.tcgp.controlplane.policy.PolicyPage;
import com.tcgp.controlplane.policy.PolicyRollbackRequest;
import com.tcgp.controlplane.policy.PolicyService;
import com.tcgp.controlplane.policy.PolicyUpdateRequest;
import com.tcgp.controlplane.policy.PolicyVersion;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import java.util.List;
import java.util.Map;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 策略治理接口（FR-POL-01/02、系统设计 §5.6/§6.2）：
 * 策略列表/详情/创建/更新与区域设备组绑定；读需 policy:read，写需 policy:write（仅 ADMIN）；
 * 仅返回当前区域绑定的策略视图，跨租户/跨区域拒绝。
 */
@RestController
@Validated
public class PolicyController {

    private final AuthorizationService authorizationService;
    private final PolicyService policyService;

    public PolicyController(
            AuthorizationService authorizationService, PolicyService policyService) {
        this.authorizationService = authorizationService;
        this.policyService = policyService;
    }

    @GetMapping("/api/v1/policies")
    public PolicyPage list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) String status) {
        authorizationService.require(
                context, Permission.POLICY_READ, context.tenantId(), context.regionId());
        return policyService.list(context, page, pageSize, status);
    }

    @GetMapping("/api/v1/policies/{policyId}")
    public Policy get(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String policyId) {
        authorizationService.require(
                context, Permission.POLICY_READ, context.tenantId(), context.regionId());
        return policyService.get(context, policyId);
    }

    @PostMapping("/api/v1/policies")
    public ResponseEntity<Policy> create(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) PolicyCreateRequest request) {
        authorizationService.require(
                context, Permission.POLICY_WRITE, context.tenantId(), context.regionId());
        return ResponseEntity.status(HttpStatus.CREATED)
                .body(policyService.create(context, request));
    }

    @PutMapping("/api/v1/policies/{policyId}")
    public Policy update(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String policyId,
            @RequestBody(required = false) PolicyUpdateRequest request) {
        authorizationService.require(
                context, Permission.POLICY_WRITE, context.tenantId(), context.regionId());
        return policyService.update(context, policyId, request);
    }

    @PostMapping("/api/v1/policies/{policyId}/bindings")
    public Policy addBinding(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String policyId,
            @RequestBody(required = false) PolicyBindingRequest request) {
        authorizationService.require(
                context, Permission.POLICY_WRITE, context.tenantId(), context.regionId());
        return policyService.addBinding(context, policyId, request);
    }

    @GetMapping("/api/v1/policies/{policyId}/versions")
    public List<PolicyVersion> versions(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String policyId) {
        authorizationService.require(
                context, Permission.POLICY_READ, context.tenantId(), context.regionId());
        return policyService.versions(context, policyId);
    }

    @PostMapping("/api/v1/policies/{policyId}/rollback")
    public Policy rollback(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String policyId,
            @RequestBody(required = false) PolicyRollbackRequest request) {
        authorizationService.require(
                context, Permission.POLICY_WRITE, context.tenantId(), context.regionId());
        return policyService.rollback(context, policyId, request);
    }

    @GetMapping("/api/v1/policies:diff")
    public List<PolicyDiff> diff(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.POLICY_READ, context.tenantId(), context.regionId());
        return policyService.diff(context);
    }

    @PostMapping("/api/v1/policies:ack")
    public Map<String, Object> ack(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) PolicyAckRequest request) {
        authorizationService.require(
                context, Permission.POLICY_WRITE, context.tenantId(), context.regionId());
        int accepted = policyService.ack(context, request);
        return Map.of("accepted", accepted);
    }
}
