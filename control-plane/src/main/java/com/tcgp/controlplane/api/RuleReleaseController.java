package com.tcgp.controlplane.api;

import com.tcgp.controlplane.configversion.ConfigVersion;
import com.tcgp.controlplane.configversion.ConfigVersionService;
import com.tcgp.controlplane.policy.DesiredPolicy;
import com.tcgp.controlplane.policy.PolicyService;
import com.tcgp.controlplane.rule.RuleReleaseService;
import com.tcgp.controlplane.rule.RuleReleaseService.AckRequest;
import com.tcgp.controlplane.rule.RuleReleaseService.ApproveRequest;
import com.tcgp.controlplane.rule.RuleReleaseService.DesiredState;
import com.tcgp.controlplane.rule.RuleReleaseService.DisableRequest;
import com.tcgp.controlplane.rule.RuleReleaseService.PublishRequest;
import com.tcgp.controlplane.rule.RuleReleaseService.ReleaseDiff;
import com.tcgp.controlplane.rule.RuleReleaseService.RollbackRequest;
import com.tcgp.controlplane.rule.RuleReleaseService.RuleRelease;
import com.tcgp.controlplane.rule.RuleValidationException;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.util.List;
import java.util.UUID;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RestController;

/**
 * 规则发布、期望状态拉取、区域上报、差异查询与回滚接口，对应系统设计 §5.5、§5.6。
 */
@RestController
public class RuleReleaseController {

    private final AuthorizationService authorizationService;
    private final RuleReleaseService releaseService;
    private final PolicyService policyService;
    private final ConfigVersionService configVersionService;

    public RuleReleaseController(
            AuthorizationService authorizationService,
            RuleReleaseService releaseService,
            PolicyService policyService,
            ConfigVersionService configVersionService) {
        this.authorizationService = authorizationService;
        this.releaseService = releaseService;
        this.policyService = policyService;
        this.configVersionService = configVersionService;
    }

    /** 区域期望状态：规则发布 + 当前区域生效策略 + 已发布配置版本（供数据面规则/策略/配置同步与对账）。 */
    public record DesiredStateResponse(
            UUID tenantId,
            UUID regionId,
            List<RuleReleaseService.DesiredRelease> releases,
            List<DesiredPolicy> policies,
            List<ConfigVersion> configs) {}

    @PostMapping("/api/v1/rules:release")
    public ResponseEntity<?> release(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody PublishRequest request) {
        authorizationService.require(
                context, Permission.RULE_WRITE, context.tenantId(), context.regionId());
        try {
            return ResponseEntity.ok(releaseService.publish(context, request, idempotencyKey));
        } catch (RuleValidationException ex) {
            return unprocessable(ex, context.requestId());
        }
    }

    @PostMapping("/api/v1/rules:approve")
    public ResponseEntity<?> approve(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody ApproveRequest request) {
        authorizationService.require(
                context, Permission.RULE_WRITE, context.tenantId(), context.regionId());
        try {
            return ResponseEntity.ok(releaseService.approve(context, request, idempotencyKey));
        } catch (RuleValidationException ex) {
            return unprocessable(ex, context.requestId());
        }
    }

    @PostMapping("/api/v1/rules:ack")
    public ResponseEntity<?> ack(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody AckRequest request) {
        authorizationService.require(
                context, Permission.RULE_WRITE, context.tenantId(), context.regionId());
        try {
            return ResponseEntity.ok(releaseService.ack(context, request, idempotencyKey));
        } catch (RuleValidationException ex) {
            return unprocessable(ex, context.requestId());
        }
    }

    @PostMapping("/api/v1/rules:disable")
    public ResponseEntity<?> disable(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody DisableRequest request) {
        authorizationService.require(
                context, Permission.RULE_WRITE, context.tenantId(), context.regionId());
        try {
            return ResponseEntity.ok(releaseService.disable(context, request, idempotencyKey));
        } catch (RuleValidationException ex) {
            return unprocessable(ex, context.requestId());
        }
    }

    @PostMapping("/api/v1/rules:rollback")
    public ResponseEntity<?> rollback(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody RollbackRequest request) {
        authorizationService.require(
                context, Permission.RULE_WRITE, context.tenantId(), context.regionId());
        try {
            return ResponseEntity.ok(releaseService.rollback(context, request, idempotencyKey));
        } catch (RuleValidationException ex) {
            return unprocessable(ex, context.requestId());
        }
    }

    @GetMapping("/api/v1/rules:releases/{releaseId}/approvals")
    public ResponseEntity<?> approvals(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable UUID releaseId) {
        authorizationService.require(
                context, Permission.RULE_READ, context.tenantId(), context.regionId());
        try {
            return ResponseEntity.ok(releaseService.approvals(context, releaseId));
        } catch (RuleValidationException ex) {
            return unprocessable(ex, context.requestId());
        }
    }

    @GetMapping("/api/v1/rules:releases")
    public List<RuleRelease> releases(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.RULE_READ, context.tenantId(), context.regionId());
        return releaseService.latestReleases(context);
    }

    @GetMapping("/api/v1/rules:desired-state")
    public DesiredStateResponse desiredState(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.RULE_READ, context.tenantId(), context.regionId());
        DesiredState state = releaseService.desiredState(context);
        return new DesiredStateResponse(
                state.tenantId(),
                state.regionId(),
                state.releases(),
                policyService.desiredPolicies(context.tenantId(), context.regionId()),
                configVersionService.latestPublished(context.tenantId(), context.regionId()));
    }

    @GetMapping("/api/v1/rules:diff")
    public List<ReleaseDiff> diff(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.RULE_READ, context.tenantId(), context.regionId());
        return releaseService.diff(context);
    }

    private static ResponseEntity<RuleController.RuleValidationResponse> unprocessable(
            RuleValidationException ex, String traceId) {
        return ResponseEntity.status(422)
                .body(RuleController.RuleValidationResponse.invalid(ex.errors(), traceId));
    }
}
