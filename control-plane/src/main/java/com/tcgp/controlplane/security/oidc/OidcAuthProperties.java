package com.tcgp.controlplane.security.oidc;

import com.tcgp.controlplane.security.Role;
import java.net.URI;
import java.time.Duration;
import java.util.ArrayList;
import java.util.EnumSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import org.springframework.boot.context.properties.ConfigurationProperties;

/**
 * OIDC 认证配置，对应 ADR-0006 与系统设计 §5.12/§8.2。
 *
 * <p>默认关闭；启用时要求配置完整、Cookie 安全属性开启，且不得与测试身份请求头并存。
 */
@ConfigurationProperties(prefix = "tcgp.auth.oidc")
public class OidcAuthProperties {

    private static final Map<String, Role> DEFAULT_GROUP_MAPPING = defaultGroupMapping();
    private static final Set<String> SUPPORTED_ALGORITHMS =
            Set.of("RS256", "RS384", "RS512", "ES256", "ES384", "ES512");

    private boolean enabled;
    private String issuer = "";
    /**
     * 可选：控制面服务端访问 IdP 发现/令牌/JWKS 的内部地址（例如容器内网地址）；
     * 未配置时与 issuer 相同。浏览器跳转的授权/登出端点仍使用对外 issuer。
     */
    private String internalIssuer = "";
    private String clientId = "";
    private String clientSecret = "";
    private String audience = "";
    private String redirectUri = "";
    private String postLoginRedirect = "/";
    private String postLogoutRedirect = "/";
    private String scope = "openid profile email";
    private String groupClaim = "groups";
    private String tenantClaim = "tenant_id";
    private String regionClaim = "region_ids";
    private String deviceGroupClaim = "device_groups";
    private String amrClaim = "amr";
    private List<String> mfaAmrValues = new ArrayList<>(List.of("mfa", "otp", "webauthn", "hwk"));
    private Set<Role> mfaRequiredRoles = EnumSet.of(Role.ADMIN, Role.AUDITOR);
    private Map<String, String> groupMapping = new LinkedHashMap<>();
    private Duration authRequestTtl = Duration.ofMinutes(5);
    private Duration sessionAbsoluteTtl = Duration.ofHours(8);
    private Duration sessionIdleTtl = Duration.ofMinutes(30);
    private Duration discoveryCacheTtl = Duration.ofMinutes(10);
    private Duration jwksCacheTtl = Duration.ofMinutes(5);
    private Duration clockSkew = Duration.ofSeconds(60);
    private boolean cookieSecure = true;
    private boolean allowInsecureCookies;
    private String sessionCookieName = "TCGP_SESSION";
    private String csrfCookieName = "TCGP_CSRF";
    private String csrfHeaderName = "X-CSRF-Token";
    private String authTxCookieName = "TCGP_AUTH_TX";
    private Duration httpConnectTimeout = Duration.ofSeconds(2);
    private Duration httpReadTimeout = Duration.ofSeconds(5);
    private List<String> allowedAlgorithms =
            new ArrayList<>(List.of("RS256", "RS384", "RS512", "ES256", "ES384", "ES512"));

    private static Map<String, Role> defaultGroupMapping() {
        Map<String, Role> mapping = new LinkedHashMap<>();
        mapping.put("tcgp-security-admin", Role.ADMIN);
        mapping.put("tcgp-operator", Role.OPERATOR);
        mapping.put("tcgp-auditor", Role.AUDITOR);
        mapping.put("tcgp-observer", Role.VIEWER);
        return Map.copyOf(mapping);
    }

    /**
     * 默认组映射叠加配置覆盖，返回不可变结果。
     */
    public Map<String, Role> effectiveGroupMapping() {
        Map<String, Role> effective = new LinkedHashMap<>(DEFAULT_GROUP_MAPPING);
        for (Map.Entry<String, String> entry : groupMapping.entrySet()) {
            String group = entry.getKey() == null ? "" : entry.getKey().trim();
            if (group.isEmpty()) {
                continue;
            }
            Role role = Role.from(entry.getValue()).orElseThrow(() -> new IllegalStateException(
                    "tcgp.auth.oidc.group-mapping 含未知角色: " + entry.getValue()));
            effective.put(group, role);
        }
        return Map.copyOf(effective);
    }

    public String effectiveAudience() {
        return isBlank(audience) ? clientId : audience;
    }

    public String normalizedIssuer() {
        return stripTrailingSlash(issuer);
    }

    public String normalizedInternalIssuer() {
        return isBlank(internalIssuer) ? null : stripTrailingSlash(internalIssuer);
    }

    public Set<String> effectiveAlgorithms() {
        Set<String> result = new java.util.LinkedHashSet<>();
        for (String algorithm : allowedAlgorithms) {
            if (!isBlank(algorithm)) {
                result.add(algorithm.trim().toUpperCase(Locale.ROOT));
            }
        }
        return Set.copyOf(result);
    }

    public Set<Role> effectiveMfaRequiredRoles() {
        return mfaRequiredRoles == null ? Set.of() : Set.copyOf(mfaRequiredRoles);
    }

    /**
     * 启动配置断言。未启用时不校验，允许测试桩或 fail-closed 生产基线。
     */
    public void validate(boolean trustedHeadersEnabled) {
        if (!enabled) {
            return;
        }
        if (trustedHeadersEnabled) {
            throw new IllegalStateException(
                    "OIDC 认证与测试身份请求头不能同时启用，请关闭 TCGP_SECURITY_TRUSTED_HEADERS_ENABLED");
        }
        requireText(issuer, "AUTH_OIDC_ISSUER");
        requireText(clientId, "AUTH_OIDC_CLIENT_ID");
        requireText(clientSecret, "AUTH_OIDC_CLIENT_SECRET");
        requireText(redirectUri, "AUTH_OIDC_REDIRECT_URI");
        validateUrl(issuer, "AUTH_OIDC_ISSUER");
        validateUrl(redirectUri, "AUTH_OIDC_REDIRECT_URI");
        if (!isBlank(internalIssuer)) {
            validateUrl(internalIssuer, "AUTH_OIDC_INTERNAL_ISSUER");
        }
        if (!allowInsecureCookies) {
            requireHttps(issuer, "AUTH_OIDC_ISSUER");
            requireHttps(redirectUri, "AUTH_OIDC_REDIRECT_URI");
            if (!isBlank(internalIssuer)) {
                requireHttps(internalIssuer, "AUTH_OIDC_INTERNAL_ISSUER");
            }
        }
        requireText(groupClaim, "tcgp.auth.oidc.group-claim");
        requireText(tenantClaim, "tcgp.auth.oidc.tenant-claim");
        requireText(regionClaim, "tcgp.auth.oidc.region-claim");
        requireText(deviceGroupClaim, "tcgp.auth.oidc.device-group-claim");
        requireText(amrClaim, "tcgp.auth.oidc.amr-claim");
        requireText(scope, "tcgp.auth.oidc.scope");
        requireText(sessionCookieName, "tcgp.auth.oidc.session-cookie-name");
        requireText(csrfCookieName, "tcgp.auth.oidc.csrf-cookie-name");
        requireText(csrfHeaderName, "tcgp.auth.oidc.csrf-header-name");
        requireText(authTxCookieName, "tcgp.auth.oidc.auth-tx-cookie-name");
        if (mfaAmrValues == null || mfaAmrValues.isEmpty()) {
            throw new IllegalStateException("tcgp.auth.oidc.mfa-amr-values 不能为空");
        }
        requireRelativeRedirect(postLoginRedirect, "AUTH_OIDC_POST_LOGIN_REDIRECT");
        requireRelativeRedirect(postLogoutRedirect, "AUTH_OIDC_POST_LOGOUT_REDIRECT");
        if (!cookieSecure && !allowInsecureCookies) {
            throw new IllegalStateException(
                    "启用 OIDC 时会话 Cookie 必须设置 Secure；仅本地 HTTP 调试可显式开启 allow-insecure-cookies");
        }
        requirePositive(authRequestTtl, "tcgp.auth.oidc.auth-request-ttl");
        requirePositive(sessionAbsoluteTtl, "tcgp.auth.oidc.session-absolute-ttl");
        requirePositive(sessionIdleTtl, "tcgp.auth.oidc.session-idle-ttl");
        requirePositive(discoveryCacheTtl, "tcgp.auth.oidc.discovery-cache-ttl");
        requirePositive(jwksCacheTtl, "tcgp.auth.oidc.jwks-cache-ttl");
        requirePositive(clockSkew, "tcgp.auth.oidc.clock-skew");
        requirePositive(httpConnectTimeout, "tcgp.auth.oidc.http-connect-timeout");
        requirePositive(httpReadTimeout, "tcgp.auth.oidc.http-read-timeout");
        if (sessionIdleTtl.compareTo(sessionAbsoluteTtl) > 0) {
            throw new IllegalStateException("会话空闲时长不能大于绝对时长");
        }
        Set<String> algorithms = effectiveAlgorithms();
        if (algorithms.isEmpty() || !SUPPORTED_ALGORITHMS.containsAll(algorithms)) {
            throw new IllegalStateException(
                    "tcgp.auth.oidc.allowed-algorithms 仅支持 " + SUPPORTED_ALGORITHMS);
        }
        effectiveGroupMapping();
    }

    private static void requireText(String value, String name) {
        if (isBlank(value)) {
            throw new IllegalStateException(name + " 不能为空");
        }
    }

    private static void validateUrl(String value, String name) {
        try {
            URI uri = URI.create(value.trim());
            String scheme = uri.getScheme() == null ? "" : uri.getScheme().toLowerCase(Locale.ROOT);
            if ((!scheme.equals("http") && !scheme.equals("https")) || uri.getHost() == null) {
                throw new IllegalStateException(name + " 必须为 http/https 绝对地址");
            }
        } catch (IllegalArgumentException ex) {
            throw new IllegalStateException(name + " 必须为合法 URL", ex);
        }
    }

    private static void requireHttps(String value, String name) {
        URI uri = URI.create(value.trim());
        if (!"https".equalsIgnoreCase(uri.getScheme())) {
            throw new IllegalStateException(name + " 在安全配置下必须使用 https");
        }
    }

    private static void requireRelativeRedirect(String value, String name) {
        if (isBlank(value) || !value.startsWith("/") || value.startsWith("//")) {
            throw new IllegalStateException(name + " 必须为站内相对路径");
        }
    }

    private static void requirePositive(Duration value, String name) {
        if (value == null || value.isZero() || value.isNegative()) {
            throw new IllegalStateException(name + " 必须大于 0");
        }
    }

    static String stripTrailingSlash(String value) {
        if (value == null) {
            return "";
        }
        String trimmed = value.trim();
        while (trimmed.endsWith("/") && trimmed.length() > 1) {
            trimmed = trimmed.substring(0, trimmed.length() - 1);
        }
        return trimmed;
    }

    private static boolean isBlank(String value) {
        return value == null || value.trim().isEmpty();
    }

    public boolean isEnabled() {
        return enabled;
    }

    public void setEnabled(boolean enabled) {
        this.enabled = enabled;
    }

    public String getIssuer() {
        return issuer;
    }

    public void setIssuer(String issuer) {
        this.issuer = issuer;
    }

    public String getInternalIssuer() {
        return internalIssuer;
    }

    public void setInternalIssuer(String internalIssuer) {
        this.internalIssuer = internalIssuer;
    }

    public String getClientId() {
        return clientId;
    }

    public void setClientId(String clientId) {
        this.clientId = clientId;
    }

    public String getClientSecret() {
        return clientSecret;
    }

    public void setClientSecret(String clientSecret) {
        this.clientSecret = clientSecret;
    }

    public String getAudience() {
        return audience;
    }

    public void setAudience(String audience) {
        this.audience = audience;
    }

    public String getRedirectUri() {
        return redirectUri;
    }

    public void setRedirectUri(String redirectUri) {
        this.redirectUri = redirectUri;
    }

    public String getPostLoginRedirect() {
        return postLoginRedirect;
    }

    public void setPostLoginRedirect(String postLoginRedirect) {
        this.postLoginRedirect = postLoginRedirect;
    }

    public String getPostLogoutRedirect() {
        return postLogoutRedirect;
    }

    public void setPostLogoutRedirect(String postLogoutRedirect) {
        this.postLogoutRedirect = postLogoutRedirect;
    }

    public String getScope() {
        return scope;
    }

    public void setScope(String scope) {
        this.scope = scope;
    }

    public String getGroupClaim() {
        return groupClaim;
    }

    public void setGroupClaim(String groupClaim) {
        this.groupClaim = groupClaim;
    }

    public String getTenantClaim() {
        return tenantClaim;
    }

    public void setTenantClaim(String tenantClaim) {
        this.tenantClaim = tenantClaim;
    }

    public String getRegionClaim() {
        return regionClaim;
    }

    public void setRegionClaim(String regionClaim) {
        this.regionClaim = regionClaim;
    }

    public String getDeviceGroupClaim() {
        return deviceGroupClaim;
    }

    public void setDeviceGroupClaim(String deviceGroupClaim) {
        this.deviceGroupClaim = deviceGroupClaim;
    }

    public String getAmrClaim() {
        return amrClaim;
    }

    public void setAmrClaim(String amrClaim) {
        this.amrClaim = amrClaim;
    }

    public List<String> getMfaAmrValues() {
        return mfaAmrValues;
    }

    public void setMfaAmrValues(List<String> mfaAmrValues) {
        this.mfaAmrValues = mfaAmrValues;
    }

    public Set<Role> getMfaRequiredRoles() {
        return mfaRequiredRoles;
    }

    public void setMfaRequiredRoles(Set<Role> mfaRequiredRoles) {
        this.mfaRequiredRoles = mfaRequiredRoles;
    }

    public Map<String, String> getGroupMapping() {
        return groupMapping;
    }

    public void setGroupMapping(Map<String, String> groupMapping) {
        this.groupMapping = groupMapping;
    }

    public Duration getAuthRequestTtl() {
        return authRequestTtl;
    }

    public void setAuthRequestTtl(Duration authRequestTtl) {
        this.authRequestTtl = authRequestTtl;
    }

    public Duration getSessionAbsoluteTtl() {
        return sessionAbsoluteTtl;
    }

    public void setSessionAbsoluteTtl(Duration sessionAbsoluteTtl) {
        this.sessionAbsoluteTtl = sessionAbsoluteTtl;
    }

    public Duration getSessionIdleTtl() {
        return sessionIdleTtl;
    }

    public void setSessionIdleTtl(Duration sessionIdleTtl) {
        this.sessionIdleTtl = sessionIdleTtl;
    }

    public Duration getDiscoveryCacheTtl() {
        return discoveryCacheTtl;
    }

    public void setDiscoveryCacheTtl(Duration discoveryCacheTtl) {
        this.discoveryCacheTtl = discoveryCacheTtl;
    }

    public Duration getJwksCacheTtl() {
        return jwksCacheTtl;
    }

    public void setJwksCacheTtl(Duration jwksCacheTtl) {
        this.jwksCacheTtl = jwksCacheTtl;
    }

    public Duration getClockSkew() {
        return clockSkew;
    }

    public void setClockSkew(Duration clockSkew) {
        this.clockSkew = clockSkew;
    }

    public boolean isCookieSecure() {
        return cookieSecure;
    }

    public void setCookieSecure(boolean cookieSecure) {
        this.cookieSecure = cookieSecure;
    }

    public boolean isAllowInsecureCookies() {
        return allowInsecureCookies;
    }

    public void setAllowInsecureCookies(boolean allowInsecureCookies) {
        this.allowInsecureCookies = allowInsecureCookies;
    }

    public String getSessionCookieName() {
        return sessionCookieName;
    }

    public void setSessionCookieName(String sessionCookieName) {
        this.sessionCookieName = sessionCookieName;
    }

    public String getCsrfCookieName() {
        return csrfCookieName;
    }

    public void setCsrfCookieName(String csrfCookieName) {
        this.csrfCookieName = csrfCookieName;
    }

    public String getCsrfHeaderName() {
        return csrfHeaderName;
    }

    public void setCsrfHeaderName(String csrfHeaderName) {
        this.csrfHeaderName = csrfHeaderName;
    }

    public String getAuthTxCookieName() {
        return authTxCookieName;
    }

    public void setAuthTxCookieName(String authTxCookieName) {
        this.authTxCookieName = authTxCookieName;
    }

    public Duration getHttpConnectTimeout() {
        return httpConnectTimeout;
    }

    public void setHttpConnectTimeout(Duration httpConnectTimeout) {
        this.httpConnectTimeout = httpConnectTimeout;
    }

    public Duration getHttpReadTimeout() {
        return httpReadTimeout;
    }

    public void setHttpReadTimeout(Duration httpReadTimeout) {
        this.httpReadTimeout = httpReadTimeout;
    }

    public List<String> getAllowedAlgorithms() {
        return allowedAlgorithms;
    }

    public void setAllowedAlgorithms(List<String> allowedAlgorithms) {
        this.allowedAlgorithms = allowedAlgorithms;
    }
}
