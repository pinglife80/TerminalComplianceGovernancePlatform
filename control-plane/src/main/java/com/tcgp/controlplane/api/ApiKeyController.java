package com.tcgp.controlplane.api;

import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.security.apikey.ApiKeyCreateRequest;
import com.tcgp.controlplane.security.apikey.ApiKeyIssued;
import com.tcgp.controlplane.security.apikey.ApiKeyListResponse;
import com.tcgp.controlplane.security.apikey.ApiKeyReasonRequest;
import com.tcgp.controlplane.security.apikey.ApiKeyService;
import com.tcgp.controlplane.security.apikey.ApiKeyView;
import org.springframework.http.CacheControl;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RestController;

/**
 * 机器身份 API Key 管理接口（FR-GOV-03、系统设计 §5.11/§6.1/§8.2/§8.4）：
 * 创建、列表、轮换与吊销；仅 ADMIN 持有 {@code auth:api_key:manage}；
 * 明文密钥只在创建/轮换响应返回一次，响应禁止缓存，不返回哈希或跨租户/区域密钥。
 */
@RestController
@Validated
public class ApiKeyController {

    private final AuthorizationService authorizationService;
    private final ApiKeyService apiKeyService;

    public ApiKeyController(
            AuthorizationService authorizationService, ApiKeyService apiKeyService) {
        this.authorizationService = authorizationService;
        this.apiKeyService = apiKeyService;
    }

    @GetMapping("/api/v1/auth/api-keys")
    public ResponseEntity<ApiKeyListResponse> list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.AUTH_API_KEY, context.tenantId(), context.regionId());
        var items = apiKeyService.list(context);
        return ResponseEntity.ok()
                .cacheControl(CacheControl.noStore())
                .body(new ApiKeyListResponse(items, items.size()));
    }

    @PostMapping("/api/v1/auth/api-keys")
    public ResponseEntity<ApiKeyIssued> create(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) ApiKeyCreateRequest request) {
        authorizationService.require(
                context, Permission.AUTH_API_KEY, context.tenantId(), context.regionId());
        return ResponseEntity.status(HttpStatus.CREATED)
                .cacheControl(CacheControl.noStore())
                .body(apiKeyService.create(context, request));
    }

    @PostMapping("/api/v1/auth/api-keys/{apiKeyId}:rotate")
    public ResponseEntity<ApiKeyIssued> rotate(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String apiKeyId,
            @RequestBody(required = false) ApiKeyReasonRequest request) {
        authorizationService.require(
                context, Permission.AUTH_API_KEY, context.tenantId(), context.regionId());
        return ResponseEntity.ok()
                .cacheControl(CacheControl.noStore())
                .body(apiKeyService.rotate(context, apiKeyId, request));
    }

    @PostMapping("/api/v1/auth/api-keys/{apiKeyId}:revoke")
    public ResponseEntity<ApiKeyView> revoke(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String apiKeyId,
            @RequestBody(required = false) ApiKeyReasonRequest request) {
        authorizationService.require(
                context, Permission.AUTH_API_KEY, context.tenantId(), context.regionId());
        return ResponseEntity.ok()
                .cacheControl(CacheControl.noStore())
                .body(apiKeyService.revoke(context, apiKeyId, request));
    }
}
