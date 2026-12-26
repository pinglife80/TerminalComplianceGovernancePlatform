package com.tcgp.controlplane.security.oidc;

import com.tcgp.controlplane.security.Role;
import java.util.EnumSet;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Set;
import java.util.UUID;
import org.springframework.stereotype.Component;

/**
 * ADR-0006 组映射、最小权限与租户/区域声明校验：
 * 未匹配组默认拒绝；ADMIN 组必须独占；多组取权限并集；ADMIN/AUDITOR 需要 MFA 声明。
 */
@Component
public class GroupRoleMapper {

    private static final int MAX_SUBJECT_LENGTH = 128;
    private static final java.util.regex.Pattern DEVICE_GROUP_PATTERN =
            java.util.regex.Pattern.compile("^[A-Za-z0-9_-]{1,64}$");

    private final OidcAuthProperties properties;

    public GroupRoleMapper(OidcAuthProperties properties) {
        this.properties = properties;
    }

    public OidcAuthenticationResult map(String subject, OidcClaims claims) {
        if (subject == null || subject.isBlank() || subject.length() > MAX_SUBJECT_LENGTH) {
            return denied("OIDC_SUBJECT_INVALID", "ID Token sub 缺失或超长", claims, "unknown");
        }
        UUID auditTenant = lenientTenant(claims);
        UUID auditRegion = lenientRegion(claims);
        String actor = subject;

        List<String> groups = claims.stringList(properties.getGroupClaim());
        if (groups.isEmpty()) {
            return new OidcAuthenticationResult.Denied(
                    "OIDC_GROUPS_MISSING", "IdP 未返回组声明", auditTenant, auditRegion, actor);
        }
        Set<Role> roles = EnumSet.noneOf(Role.class);
        var mapping = properties.effectiveGroupMapping();
        for (String group : groups) {
            Role role = mapping.get(group.trim());
            if (role != null) {
                roles.add(role);
            }
        }
        if (roles.isEmpty()) {
            return new OidcAuthenticationResult.Denied(
                    "OIDC_GROUP_UNMAPPED", "用户组未映射到平台角色", auditTenant, auditRegion, actor);
        }
        if (roles.contains(Role.ADMIN) && roles.size() > 1) {
            return new OidcAuthenticationResult.Denied(
                    "OIDC_ADMIN_GROUP_NOT_EXCLUSIVE",
                    "ADMIN 组必须独占，禁止与其他角色组合",
                    auditTenant,
                    auditRegion,
                    actor);
        }

        boolean mfaVerified = hasMfa(claims);
        Set<Role> requiredMfaRoles = properties.effectiveMfaRequiredRoles();
        if (!mfaVerified && roles.stream().anyMatch(requiredMfaRoles::contains)) {
            return new OidcAuthenticationResult.Denied(
                    "OIDC_MFA_REQUIRED", "ADMIN/AUDITOR 需要强认证 amr 声明", auditTenant, auditRegion, actor);
        }

        UUID tenantId = parseUuid(claims.text(properties.getTenantClaim()));
        if (tenantId == null) {
            return new OidcAuthenticationResult.Denied(
                    "OIDC_TENANT_CLAIM_INVALID", "tenant_id 声明缺失或格式非法", null, auditRegion, actor);
        }
        List<String> rawRegions = claims.stringList(properties.getRegionClaim());
        if (rawRegions.isEmpty()) {
            return new OidcAuthenticationResult.Denied(
                    "OIDC_REGION_CLAIM_INVALID", "region_ids 声明缺失", tenantId, null, actor);
        }
        Set<UUID> regionIds = new LinkedHashSet<>();
        for (String raw : rawRegions) {
            UUID regionId = parseUuid(raw);
            if (regionId == null) {
                return new OidcAuthenticationResult.Denied(
                        "OIDC_REGION_CLAIM_INVALID", "region_ids 声明格式非法", tenantId, null, actor);
            }
            regionIds.add(regionId);
        }
        Set<String> deviceGroups = new LinkedHashSet<>();
        for (String raw : claims.stringList(properties.getDeviceGroupClaim())) {
            String group = raw == null ? "" : raw.trim();
            if (group.isEmpty()) {
                continue;
            }
            if (!"*".equals(group) && !DEVICE_GROUP_PATTERN.matcher(group).matches()) {
                return new OidcAuthenticationResult.Denied(
                        "OIDC_DEVICE_GROUP_CLAIM_INVALID",
                        "device_groups 声明格式非法",
                        tenantId,
                        null,
                        actor);
            }
            deviceGroups.add(group);
        }
        return new OidcAuthenticationResult.Allowed(new AuthenticatedIdentity(
                subject, tenantId, regionIds, roles, mfaVerified, false, deviceGroups));
    }

    private boolean hasMfa(OidcClaims claims) {
        Set<String> accepted = new LinkedHashSet<>();
        for (String value : properties.getMfaAmrValues()) {
            if (value != null && !value.isBlank()) {
                accepted.add(value.trim().toLowerCase(Locale.ROOT));
            }
        }
        for (String amr : claims.stringList(properties.getAmrClaim())) {
            if (accepted.contains(amr.toLowerCase(Locale.ROOT))) {
                return true;
            }
        }
        return false;
    }

    private OidcAuthenticationResult.Denied denied(
            String code, String message, OidcClaims claims, String actor) {
        return new OidcAuthenticationResult.Denied(
                code, message, lenientTenant(claims), lenientRegion(claims), actor);
    }

    private UUID lenientTenant(OidcClaims claims) {
        return parseUuid(claims.text(properties.getTenantClaim()));
    }

    private UUID lenientRegion(OidcClaims claims) {
        for (String raw : claims.stringList(properties.getRegionClaim())) {
            UUID parsed = parseUuid(raw);
            if (parsed != null) {
                return parsed;
            }
        }
        return null;
    }

    private static UUID parseUuid(String raw) {
        if (raw == null) {
            return null;
        }
        String trimmed = raw.trim();
        if (trimmed.isEmpty() || trimmed.length() > 64) {
            return null;
        }
        try {
            return UUID.fromString(trimmed);
        } catch (IllegalArgumentException ex) {
            return null;
        }
    }
}
