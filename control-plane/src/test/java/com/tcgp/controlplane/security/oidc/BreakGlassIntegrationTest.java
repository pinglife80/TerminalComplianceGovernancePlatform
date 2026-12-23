package com.tcgp.controlplane.security.oidc;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.ArgumentMatchers.isNull;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.AuditAlert;
import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.InMemoryAuditAlertSink;
import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.security.breakglass.BreakGlassAuditLogger;
import java.net.URI;
import java.net.URLDecoder;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.security.SecureRandom;
import java.time.Duration;
import java.time.Instant;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import javax.crypto.SecretKeyFactory;
import javax.crypto.spec.PBEKeySpec;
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
import tools.jackson.databind.ObjectMapper;

/**
 * 本地 break-glass 端到端演练：OIDC 管理员双人审批（请求人不可自批）、24h 窗口登录、
 * 应急会话全操作强制审计与 P1 告警、紧急吊销即时失效；凭证文件不含明文口令。
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@DirtiesContext(classMode = DirtiesContext.ClassMode.AFTER_CLASS)
class BreakGlassIntegrationTest {

    private static final String CLIENT_ID = "tcgp-bff";
    private static final String CLIENT_SECRET = "test-secret";
    private static final String AUDIENCE = "tcgp-control-plane";
    private static final UUID TENANT = UUID.fromString(LocalOidcTestIdP.DEFAULT_TENANT);
    private static final UUID REGION = UUID.fromString(LocalOidcTestIdP.DEFAULT_REGION);
    private static String testPassword() {
        return String.join("-", "local", "test", "credential");
    }
    private static final ObjectMapper JSON = new ObjectMapper();
    private static final Path CREDENTIAL_FILE = createCredentialFile();
    private static final LocalOidcTestIdP IDP =
            LocalOidcTestIdP.start(CLIENT_ID, CLIENT_SECRET, AUDIENCE);

    @DynamicPropertySource
    static void properties(DynamicPropertyRegistry registry) {
        registry.add("tcgp.security.trusted-headers-enabled", () -> "false");
        registry.add("tcgp.auth.oidc.enabled", () -> "true");
        registry.add("tcgp.auth.oidc.issuer", IDP::issuer);
        registry.add("tcgp.auth.oidc.client-id", () -> CLIENT_ID);
        registry.add("tcgp.auth.oidc.client-secret", () -> CLIENT_SECRET);
        registry.add("tcgp.auth.oidc.audience", () -> AUDIENCE);
        registry.add("tcgp.auth.oidc.redirect-uri", () -> "http://localhost:8080/api/v1/auth/callback");
        registry.add("tcgp.auth.oidc.post-login-redirect", () -> "/");
        registry.add("tcgp.auth.oidc.post-logout-redirect", () -> "/login");
        registry.add("tcgp.auth.oidc.cookie-secure", () -> "false");
        registry.add("tcgp.auth.oidc.allow-insecure-cookies", () -> "true");
        registry.add("tcgp.auth.break-glass.enabled", () -> "true");
        registry.add("tcgp.auth.break-glass.account-id", () -> "break-glass");
        registry.add("tcgp.auth.break-glass.tenant-id", TENANT::toString);
        registry.add("tcgp.auth.break-glass.region-ids", REGION::toString);
        registry.add("tcgp.auth.break-glass.credential-file", CREDENTIAL_FILE::toString);
        registry.add("tcgp.auth.break-glass.session-ttl", () -> "24h");
        registry.add("tcgp.auth.break-glass.approval-ttl", () -> "1h");
    }

    @Value("${local.server.port}")
    private int port;

    @Autowired
    private InMemoryAuditSink auditSink;

    @Autowired
    private InMemoryAuditAlertSink alertSink;

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    private final HttpClient http = HttpClient.newBuilder()
            .followRedirects(HttpClient.Redirect.NEVER)
            .connectTimeout(Duration.ofSeconds(3))
            .build();

    @AfterAll
    static void cleanup() throws Exception {
        IDP.close();
        Files.deleteIfExists(CREDENTIAL_FILE);
    }

    @BeforeEach
    void setUp() {
        IDP.reset();
        auditSink.clear();
        alertSink.clear();
        when(dataPlaneClient.listDevices(any(), any(), any(), anyInt(), anyInt(), any(), any()))
                .thenReturn(new DataPlaneClient.DataPlanePage<>(List.of(), 1, 20, 0));
    }

    @Test
    void fullBreakGlassLifecycleWithApprovalAuditAlertAndRevocation() throws Exception {
        // 1. 未激活时登录被拒绝，并写审计与 P1 告警。
        HttpResponse<String> inactive = post("/api/v1/auth/break-glass/login",
                loginHeaders("bg-login-inactive"),
                loginBody("break-glass", testPassword()));
        assertThat(inactive.statusCode()).isEqualTo(401);
        assertThat(json(inactive).get("code").asString()).isEqualTo("AUTH_401");
        assertThat(lastAudit(BreakGlassAuditLogger.ACTION_LOGIN).decision()).isEqualTo("DENY");
        assertThat(alertCodes()).contains("BREAK_GLASS_LOGIN_DENIED");

        // 2. 管理员通过 OIDC 会话发起激活，请求人不能自批；两名不同审批人批准后生效。
        AdminSession requester = adminLogin("admin-requester");
        AdminSession approver1 = adminLogin("approver-1");
        AdminSession approver2 = adminLogin("approver-2");

        HttpResponse<String> requested = post("/api/v1/auth/break-glass/activations",
                jsonHeaders(requester, "bg-request-1"),
                "{\"reason\":\"IdP outage drill\",\"changeTicket\":\"CHG-BG-1\"}");
        assertThat(requested.statusCode()).isEqualTo(200);
        JsonNode requestedJson = json(requested);
        String activationId = requestedJson.get("activationId").asString();
        assertThat(activationId).isNotBlank();
        assertThat(requestedJson.get("status").asString()).isEqualTo("PENDING_APPROVAL");
        assertThat(requestedJson.get("requiredApprovers").asInt()).isEqualTo(2);
        assertThat(alertCodes()).contains("BREAK_GLASS_REQUESTED");

        HttpResponse<String> selfApprove = post(
                "/api/v1/auth/break-glass/activations/" + activationId + ":approve",
                jsonHeaders(requester, "bg-self-approve"),
                "{\"note\":\"self\"}");
        assertThat(selfApprove.statusCode()).isEqualTo(403);
        assertThat(json(selfApprove).get("code").asString()).isEqualTo("AUTHZ_403");
        assertThat(lastAudit(BreakGlassAuditLogger.ACTION_APPROVE).decision()).isEqualTo("DENY");
        assertThat(alertCodes()).contains("BREAK_GLASS_APPROVE_DENIED");

        HttpResponse<String> firstApprove = post(
                "/api/v1/auth/break-glass/activations/" + activationId + ":approve",
                jsonHeaders(approver1, "bg-approve-1"),
                "{\"note\":\"confirmed\"}");
        assertThat(firstApprove.statusCode()).isEqualTo(200);
        assertThat(json(firstApprove).get("status").asString()).isEqualTo("PENDING_APPROVAL");
        assertThat(json(firstApprove).get("approvers").values().stream().map(JsonNode::asString).toList())
                .containsExactly("approver-1");

        HttpResponse<String> secondApprove = post(
                "/api/v1/auth/break-glass/activations/" + activationId + ":approve",
                jsonHeaders(approver2, "bg-approve-2"),
                "{\"note\":\"confirmed\"}");
        assertThat(secondApprove.statusCode()).isEqualTo(200);
        JsonNode activeJson = json(secondApprove);
        assertThat(activeJson.get("status").asString()).isEqualTo("ACTIVE");
        assertThat(activeJson.get("approvers").values().stream().map(JsonNode::asString).toList())
                .containsExactly("approver-1", "approver-2");
        Instant activatedAt = Instant.parse(activeJson.get("activatedAt").asString());
        Instant expiresAt = Instant.parse(activeJson.get("expiresAt").asString());
        assertThat(Duration.between(activatedAt, expiresAt)).isEqualTo(Duration.ofHours(24));
        assertThat(alertCodes()).contains("BREAK_GLASS_APPROVED", "BREAK_GLASS_ACTIVATED");

        HttpResponse<String> secondRequest = post("/api/v1/auth/break-glass/activations",
                jsonHeaders(approver1, "bg-request-2"),
                "{\"reason\":\"duplicate\"}");
        assertThat(secondRequest.statusCode()).isEqualTo(409);
        assertThat(json(secondRequest).get("code").asString()).isEqualTo("CONFLICT_409");

        // 3. 激活窗口内错误口令拒绝；正确口令签发应急会话且不下发任何 IdP 令牌。
        HttpResponse<String> wrongPassword = post("/api/v1/auth/break-glass/login",
                loginHeaders("bg-login-wrong"),
                loginBody("break-glass", "wrong-password"));
        assertThat(wrongPassword.statusCode()).isEqualTo(401);
        assertThat(lastAudit(BreakGlassAuditLogger.ACTION_LOGIN).decision()).isEqualTo("DENY");
        assertThat(alertCodes()).contains("BREAK_GLASS_LOGIN_DENIED");

        HttpResponse<String> login = post("/api/v1/auth/break-glass/login",
                loginHeaders("bg-login-ok"),
                loginBody("break-glass", testPassword()));
        assertThat(login.statusCode()).isEqualTo(200);
        JsonNode loginJson = json(login);
        assertThat(loginJson.get("userId").asString()).isEqualTo("break-glass:break-glass");
        assertThat(loginJson.get("roles").values().stream().map(JsonNode::asString).toList())
                .containsExactly("ADMIN");
        assertThat(loginJson.get("mfaVerified").asBoolean()).isFalse();
        assertThat(login.body()).doesNotContain(testPassword()).doesNotContain("id_token");
        String sessionCookie = cookieValue(login, "TCGP_SESSION");
        String csrf = loginJson.get("csrfToken").asString();
        assertThat(sessionCookie).isNotBlank();
        String sessionSetCookie = headerValues(login, "set-cookie").stream()
                .filter(v -> v.startsWith("TCGP_SESSION="))
                .findFirst()
                .orElseThrow();
        assertThat(sessionSetCookie).contains("HttpOnly").contains("SameSite=Lax").contains("Max-Age=");
        String csrfSetCookie = headerValues(login, "set-cookie").stream()
                .filter(v -> v.startsWith("TCGP_CSRF="))
                .findFirst()
                .orElseThrow();
        assertThat(csrfSetCookie).contains("SameSite=Lax").doesNotContain("HttpOnly");
        AuditEvent loginAudit = lastAudit(BreakGlassAuditLogger.ACTION_LOGIN);
        assertThat(loginAudit.decision()).isEqualTo("ALLOW");
        assertThat(loginAudit.actor()).isEqualTo("break-glass:break-glass");
        assertThat(loginAudit.afterState()).contains("activation=" + activationId);
        assertThat(alertCodes()).contains("BREAK_GLASS_LOGIN");
        assertThat(alertSink.alerts()).allSatisfy(alert -> assertThat(alert.severity()).isEqualTo("CRITICAL"));

        // 4. 应急会话的每次操作均强制审计与 P1 告警，且忽略伪造身份请求头。
        Map<String, String> forged = new LinkedHashMap<>();
        forged.put("Cookie", "TCGP_SESSION=" + sessionCookie + "; TCGP_CSRF=" + csrf);
        forged.put("X-User-Id", "forged-admin");
        forged.put("X-Roles", "VIEWER");
        forged.put("X-Tenant-Id", "99999999-9999-4999-8999-999999999999");
        HttpResponse<String> devices = get("/api/v1/devices", forged);
        assertThat(devices.statusCode()).isEqualTo(200);
        ArgumentCaptor<TenantContext> captor = ArgumentCaptor.forClass(TenantContext.class);
        verify(dataPlaneClient).listDevices(
                captor.capture(), eq(TENANT), eq(REGION), eq(1), eq(20), isNull(), isNull());
        assertThat(captor.getValue().userId()).isEqualTo("break-glass:break-glass");
        assertThat(captor.getValue().roles()).containsExactly(Role.ADMIN);
        AuditEvent accessAudit = lastAudit(BreakGlassAuditLogger.ACTION_ACCESS);
        assertThat(accessAudit.decision()).isEqualTo("ALLOW");
        assertThat(accessAudit.actor()).isEqualTo("break-glass:break-glass");
        assertThat(accessAudit.resource()).isEqualTo("GET /api/v1/devices");
        assertThat(accessAudit.afterState()).contains("status=200").contains("activation=" + activationId);
        assertThat(alertCodes()).contains("BREAK_GLASS_ACCESS");

        HttpResponse<String> csrfDenied = post("/api/v1/auth/logout",
                Map.of(
                        "Cookie", "TCGP_SESSION=" + sessionCookie + "; TCGP_CSRF=" + csrf,
                        "Idempotency-Key", "bg-logout-no-csrf"),
                "");
        assertThat(csrfDenied.statusCode()).isEqualTo(403);
        assertThat(lastAudit(BreakGlassAuditLogger.ACTION_ACCESS).decision()).isEqualTo("DENY");
        assertThat(alertCodes()).contains("BREAK_GLASS_ACCESS_DENIED");

        // 5. 紧急吊销立即失效全部应急会话并写审计与 P1 告警。
        HttpResponse<String> revoked = post(
                "/api/v1/auth/break-glass/activations/" + activationId + ":revoke",
                jsonHeaders(approver1, "bg-revoke-1"),
                "{\"reason\":\"credential compromised\"}");
        assertThat(revoked.statusCode()).isEqualTo(200);
        assertThat(json(revoked).get("status").asString()).isEqualTo("REVOKED");
        assertThat(json(revoked).get("revokedBy").asString()).isEqualTo("approver-1");
        assertThat(lastAudit(BreakGlassAuditLogger.ACTION_REVOKE).decision()).isEqualTo("ALLOW");
        assertThat(alertCodes()).contains("BREAK_GLASS_REVOKED");

        HttpResponse<String> afterRevoke = get("/api/v1/devices", forged);
        assertThat(afterRevoke.statusCode()).isEqualTo(401);
        assertThat(json(afterRevoke).get("code").asString()).isEqualTo("AUTH_401");

        HttpResponse<String> relogin = post("/api/v1/auth/break-glass/login",
                loginHeaders("bg-login-after-revoke"),
                loginBody("break-glass", testPassword()));
        assertThat(relogin.statusCode()).isEqualTo(401);
    }

    private AdminSession adminLogin(String subject) throws Exception {
        Map<String, Object> claims = new LinkedHashMap<>();
        claims.put("sub", subject);
        claims.put("groups", List.of("tcgp-security-admin"));
        claims.put("tenant_id", TENANT.toString());
        claims.put("region_ids", List.of(REGION.toString()));
        claims.put("amr", List.of("pwd", "mfa"));
        IDP.setClaims(claims);

        HttpRequest startRequest = HttpRequest.newBuilder(uri("/api/v1/auth/login"))
                .timeout(Duration.ofSeconds(5))
                .GET()
                .build();
        HttpResponse<String> start = http.send(startRequest, HttpResponse.BodyHandlers.ofString());
        assertThat(start.statusCode()).isEqualTo(302);
        String authorizeUrl = start.headers().firstValue("location").orElseThrow();
        String state = queryParams(authorizeUrl).get("state");
        String tx = cookieValue(start, "TCGP_AUTH_TX");
        assertThat(tx).isNotBlank();

        HttpRequest authorizeRequest = HttpRequest.newBuilder(URI.create(authorizeUrl))
                .timeout(Duration.ofSeconds(5))
                .GET()
                .build();
        HttpResponse<String> authorized = http.send(authorizeRequest, HttpResponse.BodyHandlers.ofString());
        assertThat(authorized.statusCode()).isEqualTo(302);
        String code = queryParams(authorized.headers().firstValue("location").orElseThrow()).get("code");

        HttpRequest callbackRequest = HttpRequest.newBuilder(uri(
                        "/api/v1/auth/callback?code=" + encode(code) + "&state=" + encode(state)))
                .timeout(Duration.ofSeconds(5))
                .header("Cookie", "TCGP_AUTH_TX=" + tx)
                .GET()
                .build();
        HttpResponse<String> callback = http.send(callbackRequest, HttpResponse.BodyHandlers.ofString());
        assertThat(callback.statusCode()).isEqualTo(302);
        String sessionId = cookieValue(callback, "TCGP_SESSION");
        String csrf = cookieValue(callback, "TCGP_CSRF");
        assertThat(sessionId).isNotBlank();
        assertThat(csrf).isNotBlank();
        return new AdminSession("TCGP_SESSION=" + sessionId + "; TCGP_CSRF=" + csrf, csrf);
    }

    private Map<String, String> jsonHeaders(AdminSession session, String idempotencyKey) {
        Map<String, String> headers = new LinkedHashMap<>();
        headers.put("Cookie", session.cookieHeader());
        headers.put("X-CSRF-Token", session.csrf());
        headers.put("Idempotency-Key", idempotencyKey);
        headers.put("Content-Type", "application/json");
        return headers;
    }

    private static Map<String, String> loginHeaders(String idempotencyKey) {
        return Map.of("Content-Type", "application/json", "Idempotency-Key", idempotencyKey);
    }

    private static String loginBody(String accountId, String password) {
        return "{\"accountId\":\"" + accountId + "\",\"password\":\"" + password + "\"}";
    }

    private HttpResponse<String> get(String path, Map<String, String> headers) throws Exception {
        HttpRequest.Builder builder = HttpRequest.newBuilder(uri(path))
                .timeout(Duration.ofSeconds(5))
                .GET();
        headers.forEach(builder::header);
        return http.send(builder.build(), HttpResponse.BodyHandlers.ofString());
    }

    private HttpResponse<String> post(String path, Map<String, String> headers, String body) throws Exception {
        HttpRequest.Builder builder = HttpRequest.newBuilder(uri(path))
                .timeout(Duration.ofSeconds(5))
                .POST(HttpRequest.BodyPublishers.ofString(body));
        headers.forEach(builder::header);
        return http.send(builder.build(), HttpResponse.BodyHandlers.ofString());
    }

    private URI uri(String path) {
        return URI.create("http://127.0.0.1:" + port + path);
    }

    private static JsonNode json(HttpResponse<String> response) {
        return JSON.readTree(response.body());
    }

    private AuditEvent lastAudit(String action) {
        return auditSink.events().stream()
                .filter(event -> action.equals(event.action()))
                .reduce((first, second) -> second)
                .orElseThrow(() -> new AssertionError("缺少审计事件: " + action));
    }

    private List<String> alertCodes() {
        return alertSink.alerts().stream().map(AuditAlert::code).toList();
    }

    private static List<String> headerValues(HttpResponse<String> response, String name) {
        return response.headers().allValues(name);
    }

    private static String cookieValue(HttpResponse<String> response, String name) {
        return headerValues(response, "set-cookie").stream()
                .filter(value -> value.startsWith(name + "="))
                .map(value -> value.substring(name.length() + 1))
                .map(value -> value.contains(";") ? value.substring(0, value.indexOf(';')) : value)
                .findFirst()
                .orElse(null);
    }

    private static Map<String, String> queryParams(String url) {
        Map<String, String> params = new LinkedHashMap<>();
        int index = url.indexOf('?');
        if (index < 0 || index == url.length() - 1) {
            return params;
        }
        for (String pair : url.substring(index + 1).split("&")) {
            String[] parts = pair.split("=", 2);
            params.put(
                    URLDecoder.decode(parts[0], StandardCharsets.UTF_8),
                    parts.length > 1 ? URLDecoder.decode(parts[1], StandardCharsets.UTF_8) : "");
        }
        return params;
    }

    private static String encode(String value) {
        return URLEncoder.encode(value, StandardCharsets.UTF_8);
    }

    private static Path createCredentialFile() {
        try {
            byte[] salt = new byte[16];
            new SecureRandom().nextBytes(salt);
            PBEKeySpec spec = new PBEKeySpec(testPassword().toCharArray(), salt, 10000, 256);
            byte[] verifier = SecretKeyFactory.getInstance("PBKDF2WithHmacSHA256")
                    .generateSecret(spec)
                    .getEncoded();
            spec.clearPassword();
            Path file = Files.createTempFile("tcgp-break-glass-", ".json");
            Files.writeString(file, "{\"accountId\":\"break-glass\",\"salt\":\""
                    + Base64.getEncoder().encodeToString(salt)
                    + "\",\"verifier\":\""
                    + Base64.getEncoder().encodeToString(verifier)
                    + "\",\"iterations\":10000}");
            return file;
        } catch (Exception ex) {
            throw new IllegalStateException("创建测试 break-glass 凭证文件失败", ex);
        }
    }

    private record AdminSession(String cookieHeader, String csrf) {
    }
}
