package com.tcgp.controlplane.api;

import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.security.oidc.OidcAuthProperties;
import java.util.Arrays;
import java.util.EnumSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.springframework.http.CacheControl;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RestController;

/**
 * 用户与权限管理只读接口（M3-12）：采用 IdP 组映射模式，用户与组成员由企业 IdP 管理，
 * 平台仅展示当前上下文角色、角色-权限矩阵与组映射，不提供用户口令/成员 CRUD。
 */
@RestController
public class AccessController {

    static final String MANAGEMENT_MODE = "IDP_GROUP_MAPPING";
    static final String BOUNDARY =
            "用户身份与组成员由企业 IdP 管理，平台按 OIDC 组映射授权；"
                    + "本接口仅返回当前租户/区域范围内的角色矩阵与组映射，"
                    + "不返回口令、令牌、跨租户用户或 L3 明文；未映射组默认拒绝，"
                    + "ADMIN 组必须独占，ADMIN/AUDITOR 需要 MFA 声明。";

    private final AuthorizationService authorizationService;
    private final OidcAuthProperties oidcProperties;

    public AccessController(
            AuthorizationService authorizationService, OidcAuthProperties oidcProperties) {
        this.authorizationService = authorizationService;
        this.oidcProperties = oidcProperties;
    }

    @GetMapping("/api/v1/auth/access")
    public ResponseEntity<AccessOverviewResponse> overview(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.ACCESS_READ, context.tenantId(), context.regionId());
        List<String> roles = context.roles().stream()
                .map(Enum::name)
                .sorted()
                .toList();
        Set<Permission> effective = EnumSet.noneOf(Permission.class);
        for (Role role : context.roles()) {
            effective.addAll(role.permissions());
        }
        List<String> effectivePermissions = effective.stream()
                .map(Permission::id)
                .sorted()
                .toList();
        List<AccessOverviewResponse.RoleView> roleMatrix = Arrays.stream(Role.values())
                .map(role -> new AccessOverviewResponse.RoleView(
                        role.name(),
                        role.permissions().stream().map(Permission::id).sorted().toList()))
                .toList();
        List<AccessOverviewResponse.GroupMappingView> groupMappings = oidcProperties
                .effectiveGroupMapping()
                .entrySet()
                .stream()
                .sorted(Map.Entry.comparingByKey())
                .map(entry -> new AccessOverviewResponse.GroupMappingView(
                        entry.getKey(), entry.getValue().name()))
                .toList();
        List<String> mfaRequiredRoles = oidcProperties.effectiveMfaRequiredRoles().stream()
                .map(Enum::name)
                .sorted()
                .toList();
        String identitySource = oidcProperties.isEnabled() ? "OIDC" : "DEV_TRUSTED_HEADERS";
        AccessOverviewResponse body = new AccessOverviewResponse(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                roles,
                effectivePermissions,
                roleMatrix,
                oidcProperties.isEnabled(),
                MANAGEMENT_MODE,
                identitySource,
                oidcProperties.getGroupClaim(),
                oidcProperties.getTenantClaim(),
                oidcProperties.getRegionClaim(),
                mfaRequiredRoles,
                groupMappings,
                BOUNDARY);
        return ResponseEntity.ok().cacheControl(CacheControl.noStore()).body(body);
    }
}
