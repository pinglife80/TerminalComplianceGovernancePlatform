package com.tcgp.controlplane.api;

import com.tcgp.controlplane.compliance.ComplianceCatalogService;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfileCreateRequest;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfilePage;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfilePublishRequest;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfileRollbackRequest;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfileTailorRequest;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfileView;
import com.tcgp.controlplane.compliance.ComplianceModels.RuleTemplate;
import com.tcgp.controlplane.compliance.ComplianceModels.Standard;
import com.tcgp.controlplane.compliance.ComplianceModels.StandardView;
import com.tcgp.controlplane.compliance.ComplianceModels.TemplateCreateRequest;
import com.tcgp.controlplane.compliance.ComplianceModels.TemplateDetail;
import com.tcgp.controlplane.compliance.ComplianceModels.TraceView;
import com.tcgp.controlplane.compliance.ComplianceProfileService;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import java.util.List;
import java.util.UUID;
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
 * 合规标准库接口（FR-GOV-06、系统设计 §5.11）：标准/条款/规则模板查询与模板版本创建、
 * 租户区域裁剪 Profile 版本化、发布（复用规则校验/审批/灰度/回滚）与追溯。
 * 读需 rule:read，写需 rule:write（仅 ADMIN）；Profile 按当前租户/区域隔离并写合规审计。
 */
@RestController
@Validated
public class ComplianceController {

    private final AuthorizationService authorizationService;
    private final ComplianceCatalogService catalogService;
    private final ComplianceProfileService profileService;

    public ComplianceController(
            AuthorizationService authorizationService,
            ComplianceCatalogService catalogService,
            ComplianceProfileService profileService) {
        this.authorizationService = authorizationService;
        this.catalogService = catalogService;
        this.profileService = profileService;
    }

    @GetMapping("/api/v1/compliance/standards")
    public List<Standard> listStandards(@RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(context, Permission.RULE_READ, context.tenantId(), context.regionId());
        return catalogService.listStandards();
    }

    @GetMapping("/api/v1/compliance/standards/{standardCode}")
    public StandardView getStandard(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String standardCode) {
        authorizationService.require(context, Permission.RULE_READ, context.tenantId(), context.regionId());
        return catalogService.getStandard(standardCode);
    }

    @GetMapping("/api/v1/compliance/templates")
    public List<RuleTemplate> listTemplates(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(required = false) String standardCode,
            @RequestParam(required = false) String clauseId) {
        authorizationService.require(context, Permission.RULE_READ, context.tenantId(), context.regionId());
        return catalogService.listTemplates(standardCode, clauseId);
    }

    @PostMapping("/api/v1/compliance/templates")
    public ResponseEntity<RuleTemplate> createTemplate(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody TemplateCreateRequest request) {
        authorizationService.require(context, Permission.RULE_WRITE, context.tenantId(), context.regionId());
        return ResponseEntity.status(HttpStatus.CREATED)
                .body(catalogService.createTemplate(context, request, idempotencyKey));
    }

    @GetMapping("/api/v1/compliance/templates/{standardCode}/{templateKey}")
    public TemplateDetail getTemplateDetail(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String standardCode,
            @PathVariable String templateKey) {
        authorizationService.require(context, Permission.RULE_READ, context.tenantId(), context.regionId());
        return catalogService.getTemplateDetail(standardCode, templateKey);
    }

    @PostMapping("/api/v1/compliance/profiles")
    public ResponseEntity<ProfileView> createProfile(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody ProfileCreateRequest request) {
        authorizationService.require(context, Permission.RULE_WRITE, context.tenantId(), context.regionId());
        return ResponseEntity.status(HttpStatus.CREATED)
                .body(profileService.createProfile(context, request, idempotencyKey));
    }

    @GetMapping("/api/v1/compliance/profiles")
    public ProfilePage listProfiles(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) String standardCode) {
        authorizationService.require(context, Permission.RULE_READ, context.tenantId(), context.regionId());
        return profileService.listProfiles(context, standardCode, page, pageSize);
    }

    @GetMapping("/api/v1/compliance/profiles/{profileId}")
    public ProfileView getProfile(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable UUID profileId,
            @RequestParam(required = false) @Min(1) Integer version) {
        authorizationService.require(context, Permission.RULE_READ, context.tenantId(), context.regionId());
        return profileService.getProfile(context, profileId, version);
    }

    @PostMapping("/api/v1/compliance/profiles/{profileId}:tailor")
    public ProfileView tailorProfile(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable UUID profileId,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody ProfileTailorRequest request) {
        authorizationService.require(context, Permission.RULE_WRITE, context.tenantId(), context.regionId());
        return profileService.tailorProfile(context, profileId, request, idempotencyKey);
    }

    @PostMapping("/api/v1/compliance/profiles/{profileId}:publish")
    public ProfileView publishProfile(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable UUID profileId,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody(required = false) ProfilePublishRequest request) {
        authorizationService.require(context, Permission.RULE_WRITE, context.tenantId(), context.regionId());
        return profileService.publishProfile(context, profileId, request, idempotencyKey);
    }

    @PostMapping("/api/v1/compliance/profiles/{profileId}:rollback")
    public ProfileView rollbackProfile(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable UUID profileId,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @RequestBody(required = false) ProfileRollbackRequest request) {
        authorizationService.require(context, Permission.RULE_WRITE, context.tenantId(), context.regionId());
        return profileService.rollbackProfile(context, profileId, request, idempotencyKey);
    }

    @GetMapping("/api/v1/compliance/profiles/{profileId}:trace")
    public TraceView traceProfile(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable UUID profileId,
            @RequestParam(required = false) @Min(1) Integer version) {
        authorizationService.require(context, Permission.RULE_READ, context.tenantId(), context.regionId());
        return profileService.traceProfile(context, profileId, version);
    }
}
