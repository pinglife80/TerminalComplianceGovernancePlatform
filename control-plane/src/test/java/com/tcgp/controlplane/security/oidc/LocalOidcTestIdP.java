package com.tcgp.controlplane.security.oidc;

import com.sun.net.httpserver.HttpExchange;
import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.net.URLDecoder;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * 测试用本地标准 OIDC IdP：实现 discovery、authorize（PKCE S256 校验）、token（授权码与
 * 单次刷新令牌轮换）、JWKS 与 end_session 端点。
 */
final class LocalOidcTestIdP implements AutoCloseable {

    static final String DEFAULT_TENANT = "11111111-1111-4111-8111-111111111111";
    static final String DEFAULT_REGION = "22222222-2222-4222-8222-222222222222";

    private final HttpServer server;
    private final ExecutorService executor;
    private final String clientId;
    private final String clientSecret;
    private final String audience;
    private final TestJwtSupport.KeyMaterial key1 = TestJwtSupport.rsaKey("key-1");
    private final TestJwtSupport.KeyMaterial key2 = TestJwtSupport.rsaKey("key-2");

    private final Map<String, AuthorizationCode> codes = new LinkedHashMap<>();
    private final Set<String> validRefreshTokens = new LinkedHashSet<>();
    private final List<TokenRequest> tokenRequests = new CopyOnWriteArrayList<>();
    private volatile Map<String, Object> claims = new LinkedHashMap<>();
    private volatile TestJwtSupport.KeyMaterial signingKey = key1;
    private volatile List<TestJwtSupport.KeyMaterial> publishedKeys = List.of(key1);
    private volatile boolean refreshReturnsIdToken;
    private volatile long tokenTtlSeconds = 300;
    private volatile String advertisedIssuer;
    private volatile int jwksRequests;
    private volatile String lastLogoutQuery;
    private volatile boolean rejectNextCode;

    private LocalOidcTestIdP(String clientId, String clientSecret, String audience) throws IOException {
        this.clientId = clientId;
        this.clientSecret = clientSecret;
        this.audience = audience;
        this.executor = Executors.newFixedThreadPool(4);
        this.server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        this.server.setExecutor(executor);
        this.server.createContext("/", this::handle);
        this.server.start();
        reset();
    }

    static LocalOidcTestIdP start(String clientId, String clientSecret, String audience) {
        try {
            return new LocalOidcTestIdP(clientId, clientSecret, audience);
        } catch (IOException ex) {
            throw new IllegalStateException("启动本地 OIDC 测试 IdP 失败", ex);
        }
    }

    String issuer() {
        return "http://127.0.0.1:" + server.getAddress().getPort();
    }

    String advertisedIssuer() {
        return advertisedIssuer;
    }

    synchronized void setAdvertisedIssuer(String value) {
        advertisedIssuer = value;
    }

    TestJwtSupport.KeyMaterial firstKey() {
        return key1;
    }

    TestJwtSupport.KeyMaterial secondKey() {
        return key2;
    }

    synchronized void reset() {
        codes.clear();
        validRefreshTokens.clear();
        tokenRequests.clear();
        claims = new LinkedHashMap<>();
        claims.put("sub", "user-1");
        claims.put("groups", List.of("tcgp-operator"));
        claims.put("tenant_id", DEFAULT_TENANT);
        claims.put("region_ids", List.of(DEFAULT_REGION));
        claims.put("amr", List.of("pwd", "mfa"));
        signingKey = key1;
        publishedKeys = List.of(key1);
        refreshReturnsIdToken = false;
        tokenTtlSeconds = 300;
        advertisedIssuer = issuer();
        jwksRequests = 0;
        lastLogoutQuery = null;
        rejectNextCode = false;
    }

    synchronized void rejectNextAuthorizationCode() {
        rejectNextCode = true;
    }

    synchronized void setClaims(Map<String, Object> nextClaims) {
        claims = new LinkedHashMap<>(nextClaims);
    }

    synchronized Map<String, Object> claims() {
        return new LinkedHashMap<>(claims);
    }

    synchronized void setClaim(String name, Object value) {
        claims.put(name, value);
    }

    synchronized void removeClaim(String name) {
        claims.remove(name);
    }

    synchronized void setRefreshReturnsIdToken(boolean value) {
        refreshReturnsIdToken = value;
    }

    synchronized void setTokenTtlSeconds(long value) {
        tokenTtlSeconds = value;
    }

    synchronized void signWith(TestJwtSupport.KeyMaterial key) {
        signingKey = key;
    }

    synchronized void publishKeys(TestJwtSupport.KeyMaterial... keys) {
        publishedKeys = List.of(keys);
    }

    synchronized void invalidateAllRefreshTokens() {
        validRefreshTokens.clear();
    }

    synchronized int jwksRequests() {
        return jwksRequests;
    }

    synchronized List<TokenRequest> tokenRequests() {
        return List.copyOf(tokenRequests);
    }

    synchronized String lastLogoutQuery() {
        return lastLogoutQuery;
    }

    private synchronized void handle(HttpExchange exchange) throws IOException {
        try {
            String path = exchange.getRequestURI().getPath();
            String method = exchange.getRequestMethod();
            switch (path) {
                case "/.well-known/openid-configuration" -> handleDiscovery(exchange);
                case "/jwks" -> handleJwks(exchange);
                case "/authorize" -> handleAuthorize(exchange);
                case "/token" -> handleToken(exchange, method);
                case "/end_session" -> handleEndSession(exchange);
                default -> respondJson(exchange, 404, Map.of("error", "not_found"));
            }
        } catch (Exception ex) {
            respondJson(exchange, 500, Map.of(
                    "error", "server_error",
                    "error_description", ex.getClass().getSimpleName() + ": " + ex.getMessage()));
        } finally {
            exchange.close();
        }
    }

    private void handleDiscovery(HttpExchange exchange) throws IOException {
        String publicIssuer = advertisedIssuer;
        Map<String, Object> metadata = new LinkedHashMap<>();
        metadata.put("issuer", publicIssuer);
        metadata.put("authorization_endpoint", publicIssuer + "/authorize");
        metadata.put("token_endpoint", publicIssuer + "/token");
        metadata.put("jwks_uri", publicIssuer + "/jwks");
        metadata.put("end_session_endpoint", publicIssuer + "/end_session");
        metadata.put("response_types_supported", List.of("code"));
        metadata.put("subject_types_supported", List.of("public"));
        metadata.put("id_token_signing_alg_values_supported", List.of("RS256"));
        metadata.put("token_endpoint_auth_methods_supported", List.of("client_secret_post"));
        metadata.put("scopes_supported", List.of("openid", "profile", "email"));
        respondJson(exchange, 200, metadata);
    }

    private void handleJwks(HttpExchange exchange) throws IOException {
        jwksRequests++;
        List<TestJwtSupport.KeyMaterial> snapshot = publishedKeys;
        String body = TestJwtSupport.jwksJson(
                snapshot.toArray(TestJwtSupport.KeyMaterial[]::new));
        respondRaw(exchange, 200, "application/json", body);
    }

    private void handleAuthorize(HttpExchange exchange) throws IOException {
        Map<String, String> query = parseEncoded(exchange.getRequestURI().getRawQuery());
        String error = null;
        if (!"code".equals(query.get("response_type"))) {
            error = "response_type";
        } else if (!clientId.equals(query.get("client_id"))) {
            error = "client_id";
        } else if (query.get("redirect_uri") == null || query.get("redirect_uri").isBlank()) {
            error = "redirect_uri";
        } else if (query.get("code_challenge") == null
                || query.get("code_challenge").isBlank()
                || !"S256".equals(query.get("code_challenge_method"))) {
            error = "code_challenge";
        } else if (query.get("state") == null || query.get("state").isBlank()) {
            error = "state";
        } else if (query.get("nonce") == null || query.get("nonce").isBlank()) {
            error = "nonce";
        } else if (query.get("scope") == null || !query.get("scope").contains("openid")) {
            error = "scope";
        }
        if (error != null) {
            respondJson(exchange, 400, Map.of(
                    "error", "invalid_request", "error_description", "invalid " + error));
            return;
        }
        String code = "code-" + OidcTokens.randomToken(24);
        codes.put(code, new AuthorizationCode(
                query.get("redirect_uri"),
                query.get("code_challenge"),
                query.get("state"),
                query.get("nonce")));
        String location = query.get("redirect_uri")
                + (query.get("redirect_uri").contains("?") ? "&" : "?")
                + "code=" + encode(code)
                + "&state=" + encode(query.get("state"));
        exchange.getResponseHeaders().add("Location", location);
        exchange.sendResponseHeaders(302, -1);
    }

    private void handleToken(HttpExchange exchange, String method) throws IOException {
        if (!"POST".equalsIgnoreCase(method)) {
            respondJson(exchange, 405, Map.of("error", "invalid_request"));
            return;
        }
        Map<String, String> form = parseEncoded(
                new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8));
        TokenRequest request = new TokenRequest(
                form.get("grant_type"),
                form.get("code"),
                form.get("redirect_uri"),
                form.get("client_id"),
                form.get("client_secret"),
                form.get("code_verifier"),
                form.get("refresh_token"));
        tokenRequests.add(request);
        if (!clientId.equals(form.get("client_id"))
                || !clientSecret.equals(form.get("client_secret"))) {
            respondJson(exchange, 400, Map.of("error", "invalid_client"));
            return;
        }
        String grantType = form.get("grant_type");
        if ("authorization_code".equals(grantType)) {
            if (rejectNextCode) {
                rejectNextCode = false;
                respondJson(exchange, 400, Map.of("error", "invalid_grant"));
                return;
            }
            AuthorizationCode authorization = codes.remove(form.get("code"));
            if (authorization == null
                    || !authorization.redirectUri().equals(form.get("redirect_uri"))
                    || form.get("code_verifier") == null
                    || !OidcTokens.codeChallenge(form.get("code_verifier"))
                            .equals(authorization.codeChallenge())) {
                respondJson(exchange, 400, Map.of("error", "invalid_grant"));
                return;
            }
            respondJson(exchange, 200, issueTokens(claims(), authorization.nonce(), true));
            return;
        }
        if ("refresh_token".equals(grantType)) {
            String presented = form.get("refresh_token");
            if (presented == null || !validRefreshTokens.remove(presented)) {
                respondJson(exchange, 400, Map.of("error", "invalid_grant"));
                return;
            }
            respondJson(exchange, 200, issueTokens(claims(), null, refreshReturnsIdToken));
            return;
        }
        respondJson(exchange, 400, Map.of("error", "unsupported_grant_type"));
    }

    private void handleEndSession(HttpExchange exchange) throws IOException {
        lastLogoutQuery = exchange.getRequestURI().getRawQuery();
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("status", "logged_out");
        respondJson(exchange, 200, body);
    }

    private Map<String, Object> issueTokens(
            Map<String, Object> sourceClaims, String nonce, boolean includeIdToken) {
        long now = Instant.now().getEpochSecond();
        Map<String, Object> idClaims = new LinkedHashMap<>(sourceClaims);
        idClaims.put("iss", advertisedIssuer);
        idClaims.put("aud", List.of(audience));
        idClaims.put("iat", now);
        idClaims.put("exp", now + tokenTtlSeconds);
        idClaims.put("jti", OidcTokens.randomToken(12));
        if (nonce != null) {
            idClaims.put("nonce", nonce);
        }
        String accessToken = "at-" + OidcTokens.randomToken(24);
        String refreshToken = "rt-" + OidcTokens.randomToken(24);
        validRefreshTokens.add(refreshToken);
        Map<String, Object> response = new LinkedHashMap<>();
        response.put("access_token", accessToken);
        response.put("token_type", "Bearer");
        response.put("expires_in", tokenTtlSeconds);
        response.put("refresh_token", refreshToken);
        if (includeIdToken) {
            response.put("id_token", TestJwtSupport.signJwt(signingKey, idClaims));
        }
        return response;
    }

    private static void respondJson(HttpExchange exchange, int status, Map<String, Object> payload)
            throws IOException {
        respondRaw(exchange, status, "application/json", TestJwtSupport.MAPPER.writeValueAsString(payload));
    }

    private static void respondRaw(HttpExchange exchange, int status, String contentType, String body)
            throws IOException {
        byte[] bytes = body.getBytes(StandardCharsets.UTF_8);
        exchange.getResponseHeaders().set("Content-Type", contentType);
        exchange.sendResponseHeaders(status, bytes.length);
        exchange.getResponseBody().write(bytes);
    }

    private static Map<String, String> parseEncoded(String raw) {
        Map<String, String> result = new LinkedHashMap<>();
        if (raw == null || raw.isBlank()) {
            return result;
        }
        for (String pair : raw.split("&")) {
            if (pair.isEmpty()) {
                continue;
            }
            int index = pair.indexOf('=');
            String key = index < 0 ? pair : pair.substring(0, index);
            String value = index < 0 ? "" : pair.substring(index + 1);
            result.put(
                    URLDecoder.decode(key, StandardCharsets.UTF_8),
                    URLDecoder.decode(value, StandardCharsets.UTF_8));
        }
        return result;
    }

    private static String encode(String value) {
        return URLEncoder.encode(value, StandardCharsets.UTF_8);
    }

    @Override
    public void close() {
        server.stop(0);
        executor.shutdownNow();
    }

    record AuthorizationCode(
            String redirectUri, String codeChallenge, String state, String nonce) {
    }

    record TokenRequest(
            String grantType,
            String code,
            String redirectUri,
            String clientId,
            String clientSecret,
            String codeVerifier,
            String refreshToken) {
    }
}
