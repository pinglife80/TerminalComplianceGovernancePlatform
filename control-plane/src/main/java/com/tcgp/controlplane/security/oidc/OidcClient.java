package com.tcgp.controlplane.security.oidc;

import com.tcgp.controlplane.security.oidc.OidcAuthExceptions.OidcTokenExchangeException;
import com.tcgp.controlplane.security.oidc.OidcAuthExceptions.OidcUnavailableException;
import java.net.URI;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.time.Clock;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.stream.Collectors;
import org.springframework.http.MediaType;
import org.springframework.http.client.SimpleClientHttpRequestFactory;
import org.springframework.stereotype.Component;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestClientResponseException;
import org.springframework.web.util.UriComponentsBuilder;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

/**
 * 标准 OIDC RP 客户端：发现文档、授权跳转地址、令牌交换/刷新、JWKS 与 RP-initiated 登出。
 */
@Component
public class OidcClient {

    private final OidcAuthProperties properties;
    private final ObjectMapper objectMapper;
    private final RestClient restClient;
    private final Clock clock;
    private volatile CachedDiscovery discoveryCache;

    public OidcClient(OidcAuthProperties properties, ObjectMapper objectMapper, Clock clock) {
        this.properties = properties;
        this.objectMapper = objectMapper;
        this.clock = clock;
        SimpleClientHttpRequestFactory factory = new SimpleClientHttpRequestFactory();
        factory.setConnectTimeout((int) properties.getHttpConnectTimeout().toMillis());
        factory.setReadTimeout((int) properties.getHttpReadTimeout().toMillis());
        this.restClient = RestClient.builder().requestFactory(factory).build();
    }

    public OidcProviderMetadata discover() {
        Instant now = clock.instant();
        CachedDiscovery cached = discoveryCache;
        if (cached != null && now.isBefore(cached.expiresAt())) {
            return cached.metadata();
        }
        synchronized (this) {
            cached = discoveryCache;
            if (cached != null && now.isBefore(cached.expiresAt())) {
                return cached.metadata();
            }
            String discoveryBase = properties.normalizedInternalIssuer();
            if (discoveryBase == null) {
                discoveryBase = properties.normalizedIssuer();
            }
            String url = discoveryBase + "/.well-known/openid-configuration";
            JsonNode document = getJson(url, "获取 OIDC 发现文档失败");
            String issuer = requiredText(document, "issuer", "发现文档缺少 issuer");
            if (!OidcAuthProperties.stripTrailingSlash(issuer).equals(properties.normalizedIssuer())) {
                throw new OidcUnavailableException("OIDC 发现文档 issuer 与配置不一致");
            }
            OidcProviderMetadata metadata = new OidcProviderMetadata(
                    issuer,
                    requiredText(document, "authorization_endpoint", "发现文档缺少 authorization_endpoint"),
                    internalEndpoint(requiredText(document, "token_endpoint", "发现文档缺少 token_endpoint")),
                    internalEndpoint(requiredText(document, "jwks_uri", "发现文档缺少 jwks_uri")),
                    optionalText(document, "end_session_endpoint"));
            requireSecureEndpoint(metadata.authorizationEndpoint(), "authorization_endpoint");
            requireSecureEndpoint(metadata.tokenEndpoint(), "token_endpoint");
            requireSecureEndpoint(metadata.jwksUri(), "jwks_uri");
            requireSecureEndpoint(metadata.endSessionEndpoint(), "end_session_endpoint");
            discoveryCache = new CachedDiscovery(
                    metadata, now.plus(properties.getDiscoveryCacheTtl()));
            return metadata;
        }
    }

    public String authorizationUrl(String state, String nonce, String codeChallenge) {
        OidcProviderMetadata metadata = discover();
        return UriComponentsBuilder.fromUriString(metadata.authorizationEndpoint())
                .queryParam("response_type", "code")
                .queryParam("client_id", properties.getClientId())
                .queryParam("redirect_uri", properties.getRedirectUri())
                .queryParam("scope", properties.getScope())
                .queryParam("state", state)
                .queryParam("nonce", nonce)
                .queryParam("code_challenge", codeChallenge)
                .queryParam("code_challenge_method", "S256")
                .build()
                .encode()
                .toUriString();
    }

    public OidcTokenResponse exchangeCode(String code, String codeVerifier) {
        OidcProviderMetadata metadata = discover();
        Map<String, String> form = new LinkedHashMap<>();
        form.put("grant_type", "authorization_code");
        form.put("code", code);
        form.put("redirect_uri", properties.getRedirectUri());
        form.put("client_id", properties.getClientId());
        form.put("client_secret", properties.getClientSecret());
        form.put("code_verifier", codeVerifier);
        return postToken(metadata.tokenEndpoint(), form, true);
    }

    public OidcTokenResponse refresh(String refreshToken) {
        OidcProviderMetadata metadata = discover();
        Map<String, String> form = new LinkedHashMap<>();
        form.put("grant_type", "refresh_token");
        form.put("refresh_token", refreshToken);
        form.put("client_id", properties.getClientId());
        form.put("client_secret", properties.getClientSecret());
        return postToken(metadata.tokenEndpoint(), form, false);
    }

    public List<JwkKey> fetchJwks() {
        String jwksUri = discover().jwksUri();
        String body;
        try {
            body = restClient.get().uri(jwksUri).retrieve().body(String.class);
        } catch (RestClientResponseException ex) {
            throw new OidcUnavailableException(
                    "JWKS 端点返回 HTTP " + ex.getStatusCode().value(), ex);
        } catch (RuntimeException ex) {
            throw new OidcUnavailableException("JWKS 端点不可达", ex);
        }
        if (body == null || body.isBlank()) {
            throw new OidcUnavailableException("JWKS 端点返回空响应");
        }
        return JwkKeys.parse(body, objectMapper);
    }

    /**
     * RP-initiated 登出地址；IdP 未提供 end_session_endpoint 时返回 null。
     */
    public String endSessionUrl(String idTokenHint) {
        OidcProviderMetadata metadata = discover();
        String endpoint = metadata.endSessionEndpoint();
        if (endpoint == null || endpoint.isBlank()) {
            return null;
        }
        UriComponentsBuilder builder = UriComponentsBuilder.fromUriString(endpoint)
                .queryParam("client_id", properties.getClientId())
                .queryParam("post_logout_redirect_uri", absolutePostLogoutRedirect());
        if (idTokenHint != null && !idTokenHint.isBlank()) {
            builder.queryParam("id_token_hint", idTokenHint);
        }
        return builder.build().encode().toUriString();
    }

    private String absolutePostLogoutRedirect() {
        URI redirect = URI.create(properties.getRedirectUri().trim());
        String authority = redirect.getRawAuthority();
        return redirect.getScheme() + "://" + authority + properties.getPostLogoutRedirect();
    }

    private OidcTokenResponse postToken(
            String tokenEndpoint, Map<String, String> form, boolean requireIdToken) {
        String encoded = form.entrySet().stream()
                .map(entry -> URLEncoder.encode(entry.getKey(), StandardCharsets.UTF_8)
                        + "=" + URLEncoder.encode(entry.getValue(), StandardCharsets.UTF_8))
                .collect(Collectors.joining("&"));
        String body;
        try {
            body = restClient.post()
                    .uri(tokenEndpoint)
                    .contentType(MediaType.APPLICATION_FORM_URLENCODED)
                    .body(encoded)
                    .retrieve()
                    .body(String.class);
        } catch (RestClientResponseException ex) {
            int status = ex.getStatusCode().value();
            if (status >= 400 && status < 500) {
                String error = tokenError(ex.getResponseBodyAsString());
                throw new OidcTokenExchangeException(error, "令牌端点拒绝请求: " + error);
            }
            throw new OidcUnavailableException("令牌端点返回 HTTP " + status, ex);
        } catch (RuntimeException ex) {
            throw new OidcUnavailableException("令牌端点不可达", ex);
        }
        if (body == null || body.isBlank()) {
            throw new OidcUnavailableException("令牌端点返回空响应");
        }
        JsonNode document;
        try {
            document = objectMapper.readTree(body);
        } catch (Exception ex) {
            throw new OidcUnavailableException("令牌响应无法解析", ex);
        }
        String idToken = optionalText(document, "id_token");
        if (idToken == null && requireIdToken) {
            throw new OidcTokenExchangeException("invalid_response", "令牌响应缺少 id_token");
        }
        Long expiresIn = null;
        JsonNode expires = document.get("expires_in");
        if (expires != null && expires.isNumber()) {
            expiresIn = expires.asLong();
        }
        return new OidcTokenResponse(
                idToken,
                optionalText(document, "access_token"),
                optionalText(document, "refresh_token"),
                expiresIn);
    }

    private JsonNode getJson(String url, String errorMessage) {
        String body;
        try {
            body = restClient.get().uri(url).retrieve().body(String.class);
        } catch (RestClientResponseException ex) {
            throw new OidcUnavailableException(
                    errorMessage + "（HTTP " + ex.getStatusCode().value() + "）", ex);
        } catch (RuntimeException ex) {
            throw new OidcUnavailableException(errorMessage, ex);
        }
        if (body == null || body.isBlank()) {
            throw new OidcUnavailableException(errorMessage + "：空响应");
        }
        try {
            JsonNode node = objectMapper.readTree(body);
            if (node == null || !node.isObject()) {
                throw new OidcUnavailableException(errorMessage + "：响应不是 JSON 对象");
            }
            return node;
        } catch (OidcUnavailableException ex) {
            throw ex;
        } catch (Exception ex) {
            throw new OidcUnavailableException(errorMessage + "：响应无法解析", ex);
        }
    }

    private String tokenError(String responseBody) {
        if (responseBody != null && !responseBody.isBlank()) {
            try {
                JsonNode node = objectMapper.readTree(responseBody);
                String error = optionalText(node, "error");
                if (error != null) {
                    return error;
                }
            } catch (Exception ignored) {
                // 回退为通用错误码。
            }
        }
        return "token_exchange_failed";
    }

    /**
     * 服务端回连端点改写到内部 issuer；浏览器使用的授权/登出端点保持对外地址。
     */
    private String internalEndpoint(String endpoint) {
        String internalIssuer = properties.normalizedInternalIssuer();
        if (internalIssuer == null || endpoint == null) {
            return endpoint;
        }
        String publicIssuer = properties.normalizedIssuer();
        if (endpoint.startsWith(publicIssuer)) {
            return internalIssuer + endpoint.substring(publicIssuer.length());
        }
        return endpoint;
    }

    private void requireSecureEndpoint(String endpoint, String field) {
        if (endpoint == null || properties.isAllowInsecureCookies()) {
            return;
        }
        try {
            if (!"https".equalsIgnoreCase(URI.create(endpoint).getScheme())) {
                throw new OidcUnavailableException("发现文档 " + field + " 必须使用 https");
            }
        } catch (IllegalArgumentException ex) {
            throw new OidcUnavailableException("发现文档 " + field + " 不是合法 URL", ex);
        }
    }

    private static String requiredText(JsonNode node, String field, String message) {
        String value = optionalText(node, field);
        if (value == null) {
            throw new OidcUnavailableException(message);
        }
        return value;
    }

    private static String optionalText(JsonNode node, String field) {
        JsonNode value = node == null ? null : node.get(field);
        if (value == null || value.isNull() || !value.isTextual()) {
            return null;
        }
        String trimmed = value.asText().trim();
        return trimmed.isEmpty() ? null : trimmed;
    }

    private record CachedDiscovery(OidcProviderMetadata metadata, Instant expiresAt) {
    }
}
