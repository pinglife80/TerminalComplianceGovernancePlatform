package com.tcgp.controlplane.security;

import java.util.Set;
import java.util.UUID;
import java.util.regex.Pattern;
import org.springframework.stereotype.Service;

/**
 * 服务端强制授权：先校验 RBAC 权限点，再校验租户、区域与设备组数据域，默认拒绝（FR-GOV-01/02）。
 */
@Service
public class AuthorizationService {

    private static final Pattern DEVICE_GROUP_PATTERN = Pattern.compile("^[A-Za-z0-9_-]{1,64}$");

    /**
     * @param requestedTenantId 请求访问的租户，为空时取上下文租户
     * @param requestedRegionId 请求访问的区域，为空时取上下文区域
     */
    public void require(
            TenantContext context, Permission permission, UUID requestedTenantId, UUID requestedRegionId) {
        UUID targetTenantId = requestedTenantId != null ? requestedTenantId : context.tenantId();
        UUID targetRegionId = requestedRegionId != null ? requestedRegionId : context.regionId();

        boolean allowed = context.roles().stream().anyMatch(role -> role.allows(permission));
        if (!allowed) {
            throw new AccessDeniedException(
                    permission, targetTenantId, targetRegionId, AccessDeniedException.PERMISSION_DENIED);
        }
        if (!context.tenantId().equals(targetTenantId)) {
            throw new AccessDeniedException(
                    permission, targetTenantId, targetRegionId, AccessDeniedException.DATA_SCOPE_MISMATCH);
        }
        if (!context.regionId().equals(targetRegionId)) {
            throw new AccessDeniedException(
                    permission, targetTenantId, targetRegionId, AccessDeniedException.DATA_SCOPE_MISMATCH);
        }
    }

    /**
     * 在租户/区域校验之外校验显式请求的设备组过滤条件：受限主体请求未授权设备组时拒绝。
     *
     * @param requestedDeviceGroup 请求显式指定的设备组；为空表示由数据面按主体授权设备组过滤
     */
    public void require(
            TenantContext context,
            Permission permission,
            UUID requestedTenantId,
            UUID requestedRegionId,
            String requestedDeviceGroup) {
        require(context, permission, requestedTenantId, requestedRegionId);
        String normalized = normalizeDeviceGroup(requestedDeviceGroup);
        if (normalized == null) {
            return;
        }
        if (TenantContext.ALL_DEVICE_GROUPS.equals(normalized)
                || !context.deviceGroupAllowed(normalized)) {
            throw new AccessDeniedException(
                    permission,
                    requestedTenantId != null ? requestedTenantId : context.tenantId(),
                    requestedRegionId != null ? requestedRegionId : context.regionId(),
                    normalized,
                    AccessDeniedException.DEVICE_GROUP_DENIED);
        }
    }

    /**
     * 校验响应对象所属设备组是否在主体授权范围内（详情/流转的纵深防御）。
     */
    public void requireDeviceGroupAccess(
            TenantContext context,
            Permission permission,
            UUID requestedTenantId,
            UUID requestedRegionId,
            String deviceGroup) {
        if (context.deviceGroupRestricted()) {
            String normalized = normalizeDeviceGroup(deviceGroup);
            if (normalized == null || !context.deviceGroupAllowed(normalized)) {
                throw new AccessDeniedException(
                        permission,
                        requestedTenantId != null ? requestedTenantId : context.tenantId(),
                        requestedRegionId != null ? requestedRegionId : context.regionId(),
                        normalized == null ? "" : normalized,
                        AccessDeniedException.DEVICE_GROUP_DENIED);
            }
        }
    }

    public Set<String> restrictedDeviceGroups(TenantContext context) {
        return context.restrictedDeviceGroups();
    }

    /**
     * 规范化并校验查询参数中的 deviceGroup；空值返回 null，非法或通配符抛 422 语义异常。
     */
    public String normalizeDeviceGroupFilter(String raw) {
        String normalized = normalizeDeviceGroup(raw);
        if (normalized == null) {
            return null;
        }
        if (TenantContext.ALL_DEVICE_GROUPS.equals(normalized)
                || !DEVICE_GROUP_PATTERN.matcher(normalized).matches()) {
            throw new IllegalArgumentException("deviceGroup 仅允许字母、数字、下划线、连字符（1-64 字符）");
        }
        return normalized;
    }

    public static String normalizeDeviceGroup(String raw) {
        if (raw == null) {
            return null;
        }
        String trimmed = raw.trim();
        return trimmed.isEmpty() ? null : trimmed;
    }
}
