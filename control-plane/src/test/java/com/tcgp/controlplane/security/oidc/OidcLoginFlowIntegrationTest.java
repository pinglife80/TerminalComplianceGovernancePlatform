package com.tcgp.controlplane.security.oidc;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.ArgumentMatchers.isNull;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.net.URI;
import java.net.URLDecoder;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.test.annotation.DirtiesContext;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import tools.jackson.databind.JsonNode;

/**
 * 本地标准 OIDC 测试 IdP 端到端集成测试：PKCE、JWKS 轮换、组映射拒绝、会话/CSRF、
 * 刷新轮换、登出、审计与伪造请求头防护（ADR-0006）。
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@DirtiesContext(classMode = DirtiesContext.ClassMode.AFTER_CLASS)
class OidcLoginFlowIntegrationTest {

    private static final String CLIENT_ID = "tcgp-bff";
    private static final String CLIENT_SECRET = "test-secret";
    private static final String AUDIENCE = "tcgp-control-plane";
    private static final UUID TENANT = UUID.fromString(LocalOidcTestIdP.DEFAULT_TENANT);
    private static final UUID REGION_A = UUID.fromString(LocalOidcTestIdP.DEFAULT_REGION);
    private static final UUID REGION_B = UUID.fromString("33333333-3333-4333-8333-333333333333");
    private static final UUID OTHER_REGION = UUID.fromString("44444444-4444-4444-8444-444444444444");
    private static final String FORGED_TENANT = "99999999-9999-4999-8999-999999999999";

    private static final LocalOidcTestIdP IDP =
            LocalOidcTestIdP.start(CLIENT_ID, CLIENT_SECRET, AUDIENCE);

    @DynamicPropertySource
    static void oidcProperties(DynamicPropertyRegistry registry) {
        registry.add("tcgp.security.trusted-headers-enabled", () -> "false");
        registry.add("tcgp.auth.oidc.enabled", () -> "true");
        registry.add("tcgp.auth.oidc.issuer", IDP::issuer);
        registry.add("tcgp.auth.oidc.client-id", () -> CLIENT_ID);
        registry.add("tcgp.auth.oidc.client-secret", () -> CLIENT_SECRET);
        registry.add("tcgp.auth.oidc.audience", () -> AUDIENCE);
        registry.add("tcgp.auth.oidc.redirect-uri", () -> "http://localhost:8080/api/v1/auth/callback");
        registry.add("tcgp.auth.oidc.post-login-redirect", () -> "/devices");
        registry.add("tcgp.auth.oidc.post-logout-redirect", () -> "/login");
        registry.add("tcgp.auth.oidc.cookie-secure", () -> "false");
        registry.add("tcgp.auth.oidc.allow-insecure-cookies", () -> "true");
        registry.add("tcgp.auth.oidc.session-idle-ttl", () -> "30m");
        registry.add("tcgp.auth.oidc.session-absolute-ttl", () -> "8h");
    }

    @Value("${local.server.port}")
    private int port;

    @Autowired
    private InMemoryAuditSink auditSink;

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    private final HttpClient http = HttpClient.newBuilder()
            .followRedirects(HttpClient.Redirect.NEVER)
            .connectTimeout(Duration.ofSeconds(3))
            .build();

    @AfterAll
    static void stopIdp() {
        IDP.close();
    }

    @BeforeEach
    void setUp() {
        IDP.reset();
        auditSink.clear();
        when(dataPlaneClient.listDevices(any(), any(), any(), anyInt(), anyInt(), any(), any()))
                .thenReturn(new DataPlaneClient.DataPlanePage<>(List.of(), 1, 20, 0));
    }

    @Test
    void fullPkceLoginEstablishesSessionAndIgnoresForgedHeaders() throws Exception {
        LoginResult login = login();
        assertThat(login.callback().status()).isEqualTo(302);
        assertThat(login.callback().header("Location")).isEqualTo("/devices");
        assertThat(login.callback().setCookie("TCGP_AUTH_TX")).contains("Max-Age=0");
        assertThat(login.authorizeQuery())
                .containsEntry("response_type", "code")
                .containsEntry("client_id", CLIENT_ID)
                .containsEntry("redirect_uri", "http://localhost:8080/api/v1/auth/callback")
                .containsEntry("code_challenge_method", "S256");
        assertThat(login.authorizeQuery().get("scope")).contains("openid");
        assertThat(login.authorizeQuery().get("code_challenge")).hasSizeGreaterThanOrEqualTo(43);
        assertThat(login.authorizeQuery().get("state")).isNotBlank();
        assertThat(login.authorizeQuery().get("nonce")).isNotBlank();
        assertThat(login.txHeader())
                .contains("Path=/api/v1/auth")
                .contains("HttpOnly")
                .contains("SameSite=Lax");

        LocalOidcTestIdP.TokenRequest tokenRequest = lastTokenRequest();
        assertThat(tokenRequest.grantType()).isEqualTo("authorization_code");
        assertThat(tokenRequest.codeVerifier()).isNotBlank();
        assertThat(tokenRequest.redirectUri()).isEqualTo("http://localhost:8080/api/v1/auth/callback");

        AuditEvent loginAudit = lastAudit("auth.login");
        assertThat(loginAudit.decision()).isEqualTo("ALLOW");
        assertThat(loginAudit.actor()).isEqualTo("user-1");
        assertThat(loginAudit.tenantId()).isEqualTo(TENANT);
        assertThat(loginAudit.regionId()).isEqualTo(REGION_A);
        assertThat(loginAudit.roles()).containsExactly(Role.OPERATOR);
        assertThat(loginAudit.reason()).isEqualTo("mfa=true");

        String sessionCookie = login.sessionId();
        String csrf = login.csrfToken();
        assertThat(login.callback().setCookie("TCGP_SESSION"))
                .contains("Path=/")
                .contains("HttpOnly")
                .contains("SameSite=Lax")
                .contains("Max-Age=28800");
        assertThat(login.callback().setCookie("TCGP_CSRF"))
                .contains("Path=/")
                .contains("SameSite=Lax")
                .doesNotContain("HttpOnly");

        HttpResult session = get("/api/v1/auth/session", cookieHeaders(sessionCookie, csrf));
        assertThat(session.status()).isEqualTo(200);
        JsonNode sessionJson = json(session);
        assertThat(sessionJson.get("userId").asText()).isEqualTo("user-1");
        assertThat(sessionJson.get("tenantId").asText()).isEqualTo(TENANT.toString());
        assertThat(sessionJson.get("regionId").asText()).isEqualTo(REGION_A.toString());
        assertThat(sessionJson.get("csrfToken").asText()).isEqualTo(csrf);
        assertThat(sessionJson.get("mfaVerified").asBoolean()).isTrue();
        assertThat(sessionJson.get("roles").values().stream().map(JsonNode::asText).toList())
                .containsExactly("OPERATOR");
        assertThat(sessionJson.get("regions").values().stream().map(JsonNode::asText).toList())
                .containsExactly(REGION_A.toString());
        assertThat(session.body())
                .doesNotContain("id_token")
                .doesNotContain("access_token")
                .doesNotContain("refresh_token");

        Map<String, String> forgedHeaders = new LinkedHashMap<>(cookieHeaders(sessionCookie, csrf));
        forgedHeaders.put("X-Tenant-Id", FORGED_TENANT);
        forgedHeaders.put("X-User-Id", "forged-admin");
        forgedHeaders.put("X-Roles", "ADMIN");
        HttpResult devices = get("/api/v1/devices", forgedHeaders);
        assertThat(devices.status()).isEqualTo(200);
        ArgumentCaptor<TenantContext> captor = ArgumentCaptor.forClass(TenantContext.class);
        verify(dataPlaneClient).listDevices(
                captor.capture(), eq(TENANT), eq(REGION_A), eq(1), eq(20), isNull(), isNull());
        TenantContext context = captor.getValue();
        assertThat(context.tenantId()).isEqualTo(TENANT);
        assertThat(context.regionId()).isEqualTo(REGION_A);
        assertThat(context.userId()).isEqualTo("user-1");
        assertThat(context.roles()).containsExactly(Role.OPERATOR);

        HttpResult withoutCookie = get("/api/v1/devices", Map.of(
                "X-Tenant-Id", TENANT.toString(),
                "X-Region-Id", REGION_A.toString(),
                "X-Roles", "ADMIN",
                "X-User-Id", "forged-admin"));
        assertThat(withoutCookie.status()).isEqualTo(401);
        assertThat(json(withoutCookie).get("code").asText()).isEqualTo("AUTH_401");
    }

    @Test
    void rejectsUnmappedGroupsMissingClaimsAndMfaRequirements() throws Exception {
        List<DenialScenario> scenarios = List.of(
                new DenialScenario("groups_missing", claimsWithout("groups"), "OIDC_GROUPS_MISSING"),
                new DenialScenario(
                        "groups_empty",
                        claimsWith("groups", List.of()),
                        "OIDC_GROUPS_MISSING"),
                new DenialScenario(
                        "group_unmapped",
                        claimsWith("groups", List.of("tcgp-unknown")),
                        "OIDC_GROUP_UNMAPPED"),
                new DenialScenario(
                        "admin_combined",
                        claimsWith("groups", List.of("tcgp-security-admin", "tcgp-operator")),
                        "OIDC_ADMIN_GROUP_NOT_EXCLUSIVE"),
                new DenialScenario(
                        "admin_without_mfa",
                        claimsWithout("amr", "groups", "tcgp-security-admin"),
                        "OIDC_MFA_REQUIRED"),
                new DenialScenario(
                        "auditor_without_mfa",
                        claimsWith("groups", "tcgp-auditor", "amr", List.of("pwd")),
                        "OIDC_MFA_REQUIRED"),
                new DenialScenario(
                        "tenant_invalid",
                        claimsWith("tenant_id", "not-a-uuid"),
                        "OIDC_TENANT_CLAIM_INVALID"),
                new DenialScenario(
                        "region_invalid",
                        claimsWith("region_ids", List.of("bad-region")),
                        "OIDC_REGION_CLAIM_INVALID"),
                new DenialScenario(
                        "region_empty",
                        claimsWith("region_ids", List.of()),
                        "OIDC_REGION_CLAIM_INVALID"));
        for (DenialScenario scenario : scenarios) {
            IDP.reset();
            IDP.setClaims(scenario.claims());
            auditSink.clear();
            LoginResult login = login();
            assertThat(login.callback().status()).as("场景 %s", scenario.name()).isEqualTo(401);
            JsonNode body = json(login.callback());
            assertThat(body.get("code").asText()).isEqualTo("AUTH_401");
            assertThat(body.get("details").values().stream()
                            .map(detail -> detail.get("reason").asText())
                            .toList())
                    .as("场景 %s", scenario.name())
                    .contains(scenario.expectedCode());
            assertThat(login.sessionId()).as("场景 %s 不应下发会话", scenario.name()).isNull();
            AuditEvent denied = lastAudit("auth.login");
            assertThat(denied.decision()).as("场景 %s", scenario.name()).isEqualTo("DENY");
            assertThat(denied.reason())
                    .as("场景 %s", scenario.name())
                    .contains(scenario.expectedCode());
        }
    }

    @Test
    void rejectsInvalidStateBrowserBindingIdpErrorAndBadTokens() throws Exception {
        HttpResult unknownState = get(
                "/api/v1/auth/callback?code=x&state=unknown", Map.of());
        assertThat(unknownState.status()).isEqualTo(401);
        assertThat(detailReasons(unknownState)).contains("state_invalid_or_expired");
        assertThat(lastAudit("auth.login").reason()).isEqualTo("state_invalid_or_expired");

        HttpResult loginStart = get("/api/v1/auth/login", Map.of());
        String authorizeUrl = loginStart.header("Location");
        Map<String, String> authorizeQuery = queryParams(authorizeUrl);
        String state = authorizeQuery.get("state");
        HttpResult missingTx = get(
                "/api/v1/auth/callback?code=x&state=" + encode(state), Map.of());
        assertThat(missingTx.status()).isEqualTo(401);
        assertThat(detailReasons(missingTx)).contains("state_tx_mismatch");
        assertThat(lastAudit("auth.login").reason()).isEqualTo("state_tx_mismatch");

        HttpResult idpError = get(
                "/api/v1/auth/callback?error=access_denied&error_description=user%20denied",
                Map.of());
        assertThat(idpError.status()).isEqualTo(401);
        assertThat(json(idpError).get("details").get(0).get("field").asText())
                .isEqualTo("error");
        assertThat(json(idpError).get("details").get(0).get("reason").asText())
                .isEqualTo("access_denied");
        assertThat(lastAudit("auth.login").reason()).contains("idp_error:access_denied");

        loginStart = get("/api/v1/auth/login", Map.of());
        String tx = cookieValue(loginStart, "TCGP_AUTH_TX");
        String stateMissingCode = queryParams(loginStart.header("Location")).get("state");
        HttpResult missingCode = get(
                "/api/v1/auth/callback?state=" + encode(stateMissingCode),
                Map.of("Cookie", "TCGP_AUTH_TX=" + tx));
        assertThat(missingCode.status()).isEqualTo(401);
        assertThat(detailReasons(missingCode)).contains("code_missing");
        assertThat(lastAudit("auth.login").reason()).isEqualTo("code_missing");

        IDP.setTokenTtlSeconds(-600);
        LoginResult expired = login();
        assertThat(expired.callback().status()).isEqualTo(401);
        assertThat(detailReasons(expired.callback())).contains("id_token:token_expired");
        assertThat(lastAudit("auth.login").reason()).isEqualTo("id_token:token_expired");

        IDP.reset();
        IDP.rejectNextAuthorizationCode();
        LoginResult rejected = login();
        assertThat(rejected.callback().status()).isEqualTo(401);
        assertThat(detailReasons(rejected.callback()))
                .contains("token_exchange:invalid_grant");
        assertThat(lastAudit("auth.login").reason())
                .isEqualTo("token_exchange:invalid_grant");
    }

    @Test
    void refreshesJwksWhenIdpRotatesSigningKey() throws Exception {
        LoginResult first = login();
        assertThat(first.callback().status()).isEqualTo(302);
        int initialJwksRequests = IDP.jwksRequests();

        IDP.signWith(IDP.secondKey());
        IDP.publishKeys(IDP.firstKey(), IDP.secondKey());
        LoginResult rotated = login();
        assertThat(rotated.callback().status()).isEqualTo(302);
        assertThat(IDP.jwksRequests()).isGreaterThan(initialJwksRequests);

        HttpResult session = get(
                "/api/v1/auth/session", cookieHeaders(rotated.sessionId(), rotated.csrfToken()));
        assertThat(session.status()).isEqualTo(200);
        assertThat(json(session).get("userId").asText()).isEqualTo("user-1");
    }

    @Test
    void logoutRequiresCsrfTokenAndReturnsRpInitiatedUrl() throws Exception {
        LoginResult login = login();
        String sessionCookie = login.sessionId();
        String csrf = login.csrfToken();
        Map<String, String> headers = cookieHeaders(sessionCookie, csrf);

        HttpResult noCsrf = post("/api/v1/auth/logout", without(headers, "X-CSRF-Token"), "logout-no-csrf");
        assertThat(noCsrf.status()).isEqualTo(403);
        assertThat(json(noCsrf).get("code").asText()).isEqualTo("AUTHZ_403");
        assertThat(lastAudit("auth.csrf").decision()).isEqualTo("DENY");
        assertThat(lastAudit("auth.csrf").reason()).isEqualTo("csrf_token_invalid");
        assertThat(get("/api/v1/auth/session", headers).status()).isEqualTo(200);

        HttpResult wrongCsrf = post(
                "/api/v1/auth/logout", with(headers, "X-CSRF-Token", "wrong"), "logout-wrong-csrf");
        assertThat(wrongCsrf.status()).isEqualTo(403);

        HttpResult logout = post("/api/v1/auth/logout", headers, "logout-1");
        assertThat(logout.status()).isEqualTo(200);
        JsonNode body = json(logout);
        assertThat(body.get("postLogoutRedirect").asText()).isEqualTo("/login");
        String logoutUrl = body.get("logoutUrl").asText();
        assertThat(logoutUrl).contains("/end_session");
        Map<String, String> logoutQuery = queryParams(logoutUrl);
        assertThat(logoutQuery)
                .containsEntry("client_id", CLIENT_ID)
                .containsEntry("post_logout_redirect_uri", "http://localhost:8080/login");
        assertThat(logoutQuery.get("id_token_hint")).isNotBlank();
        assertThat(logout.setCookie("TCGP_SESSION")).contains("Max-Age=0");
        assertThat(logout.setCookie("TCGP_CSRF")).contains("Max-Age=0");
        AuditEvent logoutAudit = lastAudit("auth.logout");
        assertThat(logoutAudit.decision()).isEqualTo("ALLOW");
        assertThat(logoutAudit.actor()).isEqualTo("user-1");
        assertThat(get("/api/v1/auth/session", headers).status()).isEqualTo(401);
    }

    @Test
    void refreshRotatesTokensAndAuditsRoleChanges() throws Exception {
        LoginResult login = login();
        String sessionCookie = login.sessionId();
        String csrf = login.csrfToken();
        Map<String, String> headers = cookieHeaders(sessionCookie, csrf);

        HttpResult noCsrf = post("/api/v1/auth/refresh", without(headers, "X-CSRF-Token"), "refresh-no-csrf");
        assertThat(noCsrf.status()).isEqualTo(403);
        assertThat(json(noCsrf).get("code").asText()).isEqualTo("AUTHZ_403");

        HttpRequest noKey = HttpRequest.newBuilder(URI.create(api("/api/v1/auth/refresh")))
                .timeout(Duration.ofSeconds(5))
                .headers("Cookie", "TCGP_SESSION=" + sessionCookie + "; TCGP_CSRF=" + csrf)
                .header("X-CSRF-Token", csrf)
                .POST(HttpRequest.BodyPublishers.noBody())
                .build();
        HttpResponse<String> noKeyResponse = http.send(noKey, HttpResponse.BodyHandlers.ofString());
        assertThat(noKeyResponse.statusCode()).isEqualTo(422);
        assertThat(json(noKeyResponse.body()).get("code").asText()).isEqualTo("VAL_422");

        HttpResult firstRefresh = post("/api/v1/auth/refresh", headers, "refresh-1");
        assertThat(firstRefresh.status()).isEqualTo(200);
        assertThat(json(firstRefresh).get("userId").asText()).isEqualTo("user-1");
        assertThat(json(firstRefresh).get("roles").values().stream().map(JsonNode::asText).toList())
                .containsExactly("OPERATOR");
        assertThat(firstRefresh.setCookie("TCGP_SESSION"))
                .contains("TCGP_SESSION=" + sessionCookie);
        assertThat(IDP.tokenRequests().stream()
                        .filter(request -> "refresh_token".equals(request.grantType()))
                        .count())
                .isEqualTo(1);

        IDP.setRefreshReturnsIdToken(true);
        IDP.setClaim("groups", List.of("tcgp-auditor"));
        HttpResult roleChange = post("/api/v1/auth/refresh", headers, "refresh-2");
        assertThat(roleChange.status()).isEqualTo(200);
        assertThat(json(roleChange).get("roles").values().stream().map(JsonNode::asText).toList())
                .containsExactly("AUDITOR");
        AuditEvent roleAudit = lastAudit("auth.role.change");
        assertThat(roleAudit.decision()).isEqualTo("ALLOW");
        assertThat(roleAudit.beforeState()).isEqualTo("roles=OPERATOR");
        assertThat(roleAudit.afterState()).isEqualTo("roles=AUDITOR");

        IDP.invalidateAllRefreshTokens();
        HttpResult denied = post("/api/v1/auth/refresh", headers, "refresh-3");
        assertThat(denied.status()).isEqualTo(401);
        assertThat(detailReasons(denied)).contains("OIDC_REFRESH_DENIED");
        assertThat(denied.setCookie("TCGP_SESSION")).contains("Max-Age=0");
        assertThat(lastAudit("auth.refresh").decision()).isEqualTo("DENY");
        assertThat(lastAudit("auth.refresh").reason()).isEqualTo("OIDC_REFRESH_DENIED");
        assertThat(get("/api/v1/auth/session", headers).status()).isEqualTo(401);
    }

    @Test
    void multiRegionSessionSelectsAuthorizedRegionAndRejectsCrossRegion() throws Exception {
        IDP.setClaim("region_ids", List.of(REGION_B.toString(), REGION_A.toString()));
        LoginResult login = login();
        String sessionCookie = login.sessionId();
        String csrf = login.csrfToken();
        Map<String, String> cookies = cookieHeaders(sessionCookie, csrf);

        HttpResult defaultRegion = get("/api/v1/auth/session", cookies);
        assertThat(defaultRegion.status()).isEqualTo(200);
        assertThat(json(defaultRegion).get("regionId").asText()).isEqualTo(REGION_A.toString());
        assertThat(json(defaultRegion).get("regions").values().stream().map(JsonNode::asText).toList())
                .containsExactly(REGION_A.toString(), REGION_B.toString());

        Map<String, String> selectedB = new LinkedHashMap<>(cookies);
        selectedB.put("X-Region-Id", REGION_B.toString());
        HttpResult regionB = get("/api/v1/auth/session", selectedB);
        assertThat(regionB.status()).isEqualTo(200);
        assertThat(json(regionB).get("regionId").asText()).isEqualTo(REGION_B.toString());

        Map<String, String> forgedRegion = new LinkedHashMap<>(cookies);
        forgedRegion.put("X-Region-Id", OTHER_REGION.toString());
        forgedRegion.put("X-Tenant-Id", FORGED_TENANT);
        forgedRegion.put("X-Roles", "ADMIN");
        HttpResult denied = get("/api/v1/auth/session", forgedRegion);
        assertThat(denied.status()).isEqualTo(403);
        assertThat(json(denied).get("code").asText()).isEqualTo("AUTHZ_403");
        AuditEvent regionDenied = lastAudit("auth.context");
        assertThat(regionDenied.decision()).isEqualTo("DENY");
        assertThat(regionDenied.reason()).isEqualTo("region_not_allowed");
        assertThat(regionDenied.tenantId()).isEqualTo(TENANT);
        assertThat(regionDenied.actor()).isEqualTo("user-1");

        Map<String, String> malformedRegion = new LinkedHashMap<>(cookies);
        malformedRegion.put("X-Region-Id", "not-a-uuid");
        HttpResult invalid = get("/api/v1/auth/session", malformedRegion);
        assertThat(invalid.status()).isEqualTo(422);
        assertThat(json(invalid).get("code").asText()).isEqualTo("TENANT_CONTEXT_INVALID");
    }

    private LoginResult login() throws Exception {
        HttpResult start = get("/api/v1/auth/login", Map.of());
        assertThat(start.status()).isEqualTo(302);
        String authorizeUrl = start.header("Location");
        Map<String, String> authorizeQuery = queryParams(authorizeUrl);
        String tx = cookieValue(start, "TCGP_AUTH_TX");
        assertThat(tx).isNotBlank();
        String txHeader = start.setCookie("TCGP_AUTH_TX");
        assertThat(txHeader).contains("HttpOnly").contains("SameSite=Lax");

        HttpResult idpAuthorize = get(authorizeUrl, Map.of());
        assertThat(idpAuthorize.status()).isEqualTo(302);
        String callbackUrl = idpAuthorize.header("Location");
        Map<String, String> callbackQuery = queryParams(callbackUrl);
        assertThat(callbackQuery.get("state")).isEqualTo(authorizeQuery.get("state"));
        String code = callbackQuery.get("code");
        assertThat(code).isNotBlank();

        HttpResult callback = get(
                "/api/v1/auth/callback?code=" + encode(code) + "&state="
                        + encode(authorizeQuery.get("state")),
                Map.of("Cookie", "TCGP_AUTH_TX=" + tx));
        return new LoginResult(
                start,
                callback,
                authorizeQuery,
                txHeader,
                cookieValue(callback, "TCGP_SESSION"),
                cookieValue(callback, "TCGP_CSRF"));
    }

    private LocalOidcTestIdP.TokenRequest lastTokenRequest() {
        List<LocalOidcTestIdP.TokenRequest> requests = IDP.tokenRequests();
        assertThat(requests).isNotEmpty();
        return requests.get(requests.size() - 1);
    }

    private AuditEvent lastAudit(String action) {
        return auditSink.events().stream()
                .filter(event -> action.equals(event.action()))
                .reduce((first, second) -> second)
                .orElseThrow(() -> new AssertionError("缺少审计事件: " + action));
    }

    private Map<String, Object> claimsWith(Object... pairs) {
        Map<String, Object> claims = baseClaims();
        for (int i = 0; i < pairs.length; i += 2) {
            claims.put(String.valueOf(pairs[i]), pairs[i + 1]);
        }
        return claims;
    }

    private Map<String, Object> claimsWithout(String... names) {
        Map<String, Object> claims = baseClaims();
        for (String name : names) {
            claims.remove(name);
        }
        return claims;
    }

    private Map<String, Object> claimsWithout(String name, String nextName, Object value) {
        Map<String, Object> claims = claimsWithout(name);
        claims.put(nextName, value);
        return claims;
    }

    private static Map<String, Object> baseClaims() {
        Map<String, Object> claims = new LinkedHashMap<>();
        claims.put("sub", "user-1");
        claims.put("groups", List.of("tcgp-operator"));
        claims.put("tenant_id", TENANT.toString());
        claims.put("region_ids", List.of(REGION_A.toString()));
        claims.put("amr", List.of("pwd", "mfa"));
        return claims;
    }

    private Map<String, String> cookieHeaders(String sessionId, String csrf) {
        Map<String, String> headers = new LinkedHashMap<>();
        headers.put("Cookie", "TCGP_SESSION=" + sessionId + "; TCGP_CSRF=" + csrf);
        headers.put("X-CSRF-Token", csrf);
        return headers;
    }

    private static Map<String, String> without(Map<String, String> headers, String name) {
        Map<String, String> copy = new LinkedHashMap<>(headers);
        copy.remove(name);
        return copy;
    }

    private static Map<String, String> with(
            Map<String, String> headers, String name, String value) {
        Map<String, String> copy = new LinkedHashMap<>(headers);
        copy.put(name, value);
        return copy;
    }

    private String api(String path) {
        return "http://127.0.0.1:" + port + path;
    }

    private HttpResult get(String pathOrUrl, Map<String, String> headers) throws Exception {
        return send("GET", pathOrUrl.startsWith("http") ? pathOrUrl : api(pathOrUrl), headers, null);
    }

    private HttpResult post(
            String pathOrUrl, Map<String, String> headers, String idempotencyKey) throws Exception {
        Map<String, String> all = new LinkedHashMap<>(headers);
        if (idempotencyKey != null) {
            all.put("Idempotency-Key", idempotencyKey);
        }
        return send("POST", pathOrUrl.startsWith("http") ? pathOrUrl : api(pathOrUrl), all, "");
    }

    private HttpResult send(
            String method, String url, Map<String, String> headers, String body) throws Exception {
        HttpRequest.Builder builder = HttpRequest.newBuilder(URI.create(url))
                .timeout(Duration.ofSeconds(5));
        headers.forEach(builder::header);
        if ("POST".equals(method)) {
            builder.POST(HttpRequest.BodyPublishers.ofString(body == null ? "" : body));
        } else {
            builder.GET();
        }
        HttpResponse<String> response = http.send(builder.build(), HttpResponse.BodyHandlers.ofString());
        return new HttpResult(response.statusCode(), response.headers().map(), response.body());
    }

    private static JsonNode json(HttpResult result) {
        return TestJwtSupport.MAPPER.readTree(result.body());
    }

    private static JsonNode json(String body) {
        return TestJwtSupport.MAPPER.readTree(body);
    }

    private static List<String> detailReasons(HttpResult result) {
        return json(result).get("details").values().stream()
                .map(detail -> detail.get("reason").asText())
                .toList();
    }

    private static String cookieValue(HttpResult result, String name) {
        String header = result.setCookie(name);
        if (header == null) {
            return null;
        }
        int start = header.indexOf('=') + 1;
        int end = header.indexOf(';');
        String value = end < 0 ? header.substring(start) : header.substring(start, end);
        return value.isEmpty() ? null : value;
    }

    private static Map<String, String> queryParams(String url) {
        URI uri = URI.create(url);
        Map<String, String> result = new LinkedHashMap<>();
        String raw = uri.getRawQuery();
        if (raw == null || raw.isBlank()) {
            return result;
        }
        for (String pair : raw.split("&")) {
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

    private record HttpResult(int status, Map<String, List<String>> headers, String body) {

        String header(String name) {
            return headers.entrySet().stream()
                    .filter(entry -> entry.getKey() != null && entry.getKey().equalsIgnoreCase(name))
                    .flatMap(entry -> entry.getValue().stream())
                    .findFirst()
                    .orElse(null);
        }

        String setCookie(String name) {
            return headers.entrySet().stream()
                    .filter(entry -> entry.getKey() != null && entry.getKey().equalsIgnoreCase("Set-Cookie"))
                    .flatMap(entry -> entry.getValue().stream())
                    .filter(value -> value.startsWith(name + "="))
                    .findFirst()
                    .orElse(null);
        }
    }

    private record LoginResult(
            HttpResult loginStart,
            HttpResult callback,
            Map<String, String> authorizeQuery,
            String txHeader,
            String sessionId,
            String csrfToken) {
    }

    private record DenialScenario(String name, Map<String, Object> claims, String expectedCode) {
    }
}
