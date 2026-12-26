package com.tcgp.controlplane.api;

import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.Size;
import java.time.Instant;
import java.util.UUID;
import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 门户检测结果列表 BFF 接口。当前沿用 {@code device:read} 作为页面读取权限，
 * 待权限模型拆分后再引入独立的检测结果读取权限。
 */
@RestController
@RequestMapping("/api/v1/compliance-results")
@Validated
public class ComplianceResultController {

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;

    public ComplianceResultController(
            AuthorizationService authorizationService, DataPlaneClient dataPlaneClient) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
    }

    @GetMapping
    public PageResponse<DataPlaneClient.ComplianceResult> list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(required = false) UUID tenantId,
            @RequestParam(required = false) UUID regionId,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) String verdict,
            @RequestParam(required = false) String riskLevel,
            @RequestParam(required = false) String deviceIdHash,
            @RequestParam(required = false) String ruleId,
            @RequestParam(required = false)
                    @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME) Instant startTime,
            @RequestParam(required = false)
                    @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME) Instant endTime,
            @RequestParam(required = false) String deviceGroup) {
        if (startTime != null && endTime != null && startTime.isAfter(endTime)) {
            throw new IllegalArgumentException("startTime 必须早于或等于 endTime");
        }
        UUID targetTenantId = tenantId != null ? tenantId : context.tenantId();
        UUID targetRegionId = regionId != null ? regionId : context.regionId();
        String normalizedGroup = authorizationService.normalizeDeviceGroupFilter(deviceGroup);
        authorizationService.require(
                context, Permission.DEVICE_READ, targetTenantId, targetRegionId, normalizedGroup);
        return PageResponse.from(normalizedGroup == null
                ? dataPlaneClient.listComplianceResults(
                        context,
                        targetTenantId,
                        targetRegionId,
                        page,
                        pageSize,
                        verdict,
                        riskLevel,
                        deviceIdHash,
                        ruleId,
                        startTime,
                        endTime)
                : dataPlaneClient.listComplianceResults(
                        context,
                        targetTenantId,
                        targetRegionId,
                        page,
                        pageSize,
                        verdict,
                        riskLevel,
                        deviceIdHash,
                        ruleId,
                        startTime,
                        endTime,
                        normalizedGroup));
    }

    @GetMapping("/{resultId}")
    public DataPlaneClient.ComplianceResult get(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable @Size(max = 128) String resultId,
            @RequestParam(required = false) UUID tenantId,
            @RequestParam(required = false) UUID regionId) {
        UUID targetTenantId = tenantId != null ? tenantId : context.tenantId();
        UUID targetRegionId = regionId != null ? regionId : context.regionId();
        authorizationService.require(context, Permission.DEVICE_READ, targetTenantId, targetRegionId);
        DataPlaneClient.ComplianceResult result =
                dataPlaneClient.getComplianceResult(context, targetTenantId, targetRegionId, resultId);
        authorizationService.requireDeviceGroupAccess(
                context, Permission.DEVICE_READ, targetTenantId, targetRegionId, result.deviceGroup());
        return result;
    }
}
