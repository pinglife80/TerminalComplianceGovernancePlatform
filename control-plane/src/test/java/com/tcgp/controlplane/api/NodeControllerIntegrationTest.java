package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicInteger;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.resttestclient.TestRestTemplate;
import org.springframework.boot.resttestclient.autoconfigure.AutoConfigureTestRestTemplate;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.http.HttpEntity;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.test.context.bean.override.mockito.MockitoSpyBean;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class NodeControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final UUID OTHER_REGION_ID = UUID.fromString("33333333-3333-4333-8333-333333333333");
    private static final UUID OTHER_TENANT_ID = UUID.fromString("44444444-4444-4444-8444-444444444444");
    private static final ObjectMapper JSON = new ObjectMapper();
    private static final AtomicInteger SEQ = new AtomicInteger();

    @Autowired
    private TestRestTemplate restTemplate;

    @MockitoSpyBean(name = "auditChainSink")
    private InMemoryAuditSink auditSink;

    @BeforeEach
    void setUp() {
        auditSink.clear();
    }

    @Test
    void nodeLifecycleRegistrationHeartbeatDrainUpgradeRevokeAudit() {
        String tenant = TENANT_ID.toString();
        String region = REGION_ID.toString();
        String nodeId = "node-e2e-" + SEQ.incrementAndGet();

        Map<String, Object> tokenRequest = new LinkedHashMap<>();
        tokenRequest.put("ttlSeconds", 300);
        tokenRequest.put("note", "e2e 节点注册");
        ResponseEntity<String> issued = restTemplate.exchange(
                "/api/v1/nodes/registration-tokens",
                HttpMethod.POST,
                new HttpEntity<>(tokenRequest, jsonHeaders("ADMIN", TENANT_ID, REGION_ID)),
                String.class);
        assertThat(issued.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        assertThat(issued.getHeaders().getCacheControl()).contains("no-store");
        JsonNode tokenBody = JSON.readTree(issued.getBody());
        String registrationToken = tokenBody.get("token").asString();
        assertThat(registrationToken).hasSizeGreaterThanOrEqualTo(40);
        assertThat(tokenBody.get("tenantId").asString()).isEqualTo(tenant);
        assertThat(tokenBody.get("regionId").asString()).isEqualTo(region);

        Map<String, Object> register = new LinkedHashMap<>();
        register.put("nodeId", nodeId);
        register.put("name", "区域数据面");
        register.put("role", "DATA_PLANE");
        register.put("agentVersion", "1.0.0");
        register.put("capacity", Map.of("cpu_cores", 8, "go_version", "go1.26"));
        ResponseEntity<String> registered = restTemplate.exchange(
                "/api/v1/nodes/register",
                HttpMethod.POST,
                new HttpEntity<>(register, nodeHeaders(registrationToken)),
                String.class);
        assertThat(registered.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        assertThat(registered.getHeaders().getCacheControl()).contains("no-store");
        JsonNode registeredBody = JSON.readTree(registered.getBody());
        String nodeToken = registeredBody.get("nodeToken").asString();
        assertThat(nodeToken).hasSizeGreaterThanOrEqualTo(40);
        JsonNode node = registeredBody.get("node");
        assertThat(node.get("nodeId").asString()).isEqualTo(nodeId);
        assertThat(node.get("role").asString()).isEqualTo("DATA_PLANE");
        assertThat(node.get("status").asString()).isEqualTo("PENDING");
        assertThat(node.get("health").asString()).isEqualTo("UNKNOWN");
        assertThat(node.get("capacity").get("cpu_cores").asInt()).isEqualTo(8);
        assertThat(registered.getBody()).doesNotContain("tokenHash");

        // 一次性注册令牌不可复用。
        ResponseEntity<ApiError> reused = restTemplate.exchange(
                "/api/v1/nodes/register",
                HttpMethod.POST,
                new HttpEntity<>(register, nodeHeaders(registrationToken)),
                ApiError.class);
        assertThat(reused.getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        assertThat(reused.getBody().code()).isEqualTo("AUTH_401");

        Map<String, Object> heartbeat = new LinkedHashMap<>();
        heartbeat.put("nodeId", nodeId);
        heartbeat.put("agentVersion", "1.0.0");
        heartbeat.put("capacity", Map.of("cpu_cores", 8));
        ResponseEntity<String> beat = restTemplate.exchange(
                "/api/v1/nodes:heartbeat",
                HttpMethod.POST,
                new HttpEntity<>(heartbeat, nodeHeaders(nodeToken)),
                String.class);
        assertThat(beat.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode beatBody = JSON.readTree(beat.getBody());
        assertThat(beatBody.get("node").get("status").asString()).isEqualTo("ONLINE");
        assertThat(beatBody.get("node").get("health").asString()).isEqualTo("ONLINE");
        assertThat(beatBody.get("node").get("lastHeartbeatAt").isNull()).isFalse();
        assertThat(beat.getBody()).doesNotContain(nodeToken);

        ResponseEntity<String> listed = restTemplate.exchange(
                "/api/v1/nodes?status=ONLINE&page=1&pageSize=20",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", TENANT_ID, REGION_ID)),
                String.class);
        assertThat(listed.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode listedBody = JSON.readTree(listed.getBody());
        assertThat(listedBody.get("total").asInt()).isGreaterThanOrEqualTo(1);
        assertThat(listed.getBody()).contains(nodeId).doesNotContain(nodeToken).doesNotContain("tokenHash");

        ResponseEntity<String> otherRegion = restTemplate.exchange(
                "/api/v1/nodes",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", TENANT_ID, OTHER_REGION_ID)),
                String.class);
        assertThat(otherRegion.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(otherRegion.getBody()).doesNotContain(nodeId);
        ResponseEntity<ApiError> otherRegionDrain = restTemplate.exchange(
                "/api/v1/nodes/" + nodeId + ":drain",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("reason", "跨区域"), jsonHeaders("ADMIN", TENANT_ID, OTHER_REGION_ID)),
                ApiError.class);
        assertThat(otherRegionDrain.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        ResponseEntity<String> otherTenantList = restTemplate.exchange(
                "/api/v1/nodes",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", OTHER_TENANT_ID, REGION_ID)),
                String.class);
        assertThat(otherTenantList.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(otherTenantList.getBody()).doesNotContain(nodeId);

        ResponseEntity<ApiError> operatorDrain = restTemplate.exchange(
                "/api/v1/nodes/" + nodeId + ":drain",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("reason", "维护窗口"), jsonHeaders("OPERATOR", TENANT_ID, REGION_ID)),
                ApiError.class);
        assertThat(operatorDrain.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(operatorDrain.getBody().code()).isEqualTo("AUTHZ_403");

        ResponseEntity<String> drained = restTemplate.exchange(
                "/api/v1/nodes/" + nodeId + ":drain",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("reason", "维护窗口"), jsonHeaders("ADMIN", TENANT_ID, REGION_ID)),
                String.class);
        assertThat(drained.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(drained.getBody()).get("status").asString()).isEqualTo("DRAINING");
        assertThat(JSON.readTree(drained.getBody()).get("drainReason").asString()).isEqualTo("维护窗口");

        ResponseEntity<String> beatWhileDraining = restTemplate.exchange(
                "/api/v1/nodes:heartbeat",
                HttpMethod.POST,
                new HttpEntity<>(heartbeat, nodeHeaders(nodeToken)),
                String.class);
        assertThat(JSON.readTree(beatWhileDraining.getBody()).get("node").get("status").asString())
                .isEqualTo("DRAINING");

        ResponseEntity<String> resumed = restTemplate.exchange(
                "/api/v1/nodes/" + nodeId + ":resume",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("reason", "维护完成"), jsonHeaders("ADMIN", TENANT_ID, REGION_ID)),
                String.class);
        assertThat(resumed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(resumed.getBody()).get("status").asString()).isEqualTo("ONLINE");

        ResponseEntity<String> upgradeRequest = restTemplate.exchange(
                "/api/v1/nodes/" + nodeId + ":upgrade",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("targetVersion", "2.0.0", "reason", "补丁升级"),
                        jsonHeaders("ADMIN", TENANT_ID, REGION_ID)),
                String.class);
        assertThat(upgradeRequest.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode upgrading = JSON.readTree(upgradeRequest.getBody());
        assertThat(upgrading.get("status").asString()).isEqualTo("UPGRADING");
        assertThat(upgrading.get("targetVersion").asString()).isEqualTo("2.0.0");

        ResponseEntity<String> beatOldVersion = restTemplate.exchange(
                "/api/v1/nodes:heartbeat",
                HttpMethod.POST,
                new HttpEntity<>(heartbeat, nodeHeaders(nodeToken)),
                String.class);
        assertThat(JSON.readTree(beatOldVersion.getBody()).get("node").get("status").asString())
                .isEqualTo("UPGRADING");
        Map<String, Object> upgradedHeartbeat = new LinkedHashMap<>(heartbeat);
        upgradedHeartbeat.put("agentVersion", "2.0.0");
        ResponseEntity<String> beatNewVersion = restTemplate.exchange(
                "/api/v1/nodes:heartbeat",
                HttpMethod.POST,
                new HttpEntity<>(upgradedHeartbeat, nodeHeaders(nodeToken)),
                String.class);
        JsonNode upgradedNode = JSON.readTree(beatNewVersion.getBody()).get("node");
        assertThat(upgradedNode.get("status").asString()).isEqualTo("ONLINE");
        assertThat(upgradedNode.get("targetVersion").isNull()).isTrue();
        assertThat(upgradedNode.get("agentVersion").asString()).isEqualTo("2.0.0");

        ResponseEntity<String> revoked = restTemplate.exchange(
                "/api/v1/nodes/" + nodeId + ":revoke",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("reason", "节点下线"), jsonHeaders("ADMIN", TENANT_ID, REGION_ID)),
                String.class);
        assertThat(revoked.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(revoked.getBody()).get("status").asString()).isEqualTo("REVOKED");
        assertThat(JSON.readTree(revoked.getBody()).get("health").asString()).isEqualTo("REVOKED");
        ResponseEntity<ApiError> revokedBeat = restTemplate.exchange(
                "/api/v1/nodes:heartbeat",
                HttpMethod.POST,
                new HttpEntity<>(upgradedHeartbeat, nodeHeaders(nodeToken)),
                ApiError.class);
        assertThat(revokedBeat.getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);

        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("node.registration_token.create");
            assertThat(event.afterState()).contains("expiresAt=").doesNotContain(registrationToken);
        });
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("node.register");
            assertThat(event.resource()).isEqualTo("node:" + nodeId);
            assertThat(event.afterState()).contains("status=PENDING").doesNotContain(nodeToken);
        });
        for (String action : new String[]{
                "node.online", "node.drain", "node.resume", "node.upgrade",
                "node.upgrade.complete", "node.revoke"}) {
            assertThat(auditSink.events()).anySatisfy(event -> {
                assertThat(event.action()).isEqualTo(action);
                assertThat(event.resource()).isEqualTo("node:" + nodeId);
            });
        }
    }

    @Test
    void nodeRegistrationRejectsInvalidTokensRolesAndValidation() {
        Map<String, Object> register = new LinkedHashMap<>();
        register.put("nodeId", "node-invalid");
        register.put("role", "DATA_PLANE");
        register.put("agentVersion", "1.0.0");
        ResponseEntity<ApiError> missingToken = restTemplate.exchange(
                "/api/v1/nodes/register",
                HttpMethod.POST,
                new HttpEntity<>(register, nodeHeaders(null)),
                ApiError.class);
        assertThat(missingToken.getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        ResponseEntity<ApiError> invalidToken = restTemplate.exchange(
                "/api/v1/nodes/register",
                HttpMethod.POST,
                new HttpEntity<>(register, nodeHeaders("not-a-real-token")),
                ApiError.class);
        assertThat(invalidToken.getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);

        ResponseEntity<ApiError> operatorIssue = restTemplate.exchange(
                "/api/v1/nodes/registration-tokens",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("ttlSeconds", 300), jsonHeaders("OPERATOR", TENANT_ID, REGION_ID)),
                ApiError.class);
        assertThat(operatorIssue.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        ResponseEntity<ApiError> badTtl = restTemplate.exchange(
                "/api/v1/nodes/registration-tokens",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("ttlSeconds", 10), jsonHeaders("ADMIN", TENANT_ID, REGION_ID)),
                ApiError.class);
        assertThat(badTtl.getStatusCode()).isEqualTo(HttpStatus.valueOf(422));

        Map<String, Object> issuedRequest = Map.of("ttlSeconds", 300);
        ResponseEntity<String> issued = restTemplate.exchange(
                "/api/v1/nodes/registration-tokens",
                HttpMethod.POST,
                new HttpEntity<>(issuedRequest, jsonHeaders("ADMIN", TENANT_ID, REGION_ID)),
                String.class);
        String token = JSON.readTree(issued.getBody()).get("token").asString();

        Map<String, Object> badRole = new LinkedHashMap<>(register);
        badRole.put("role", "BOGUS");
        ResponseEntity<ApiError> badRoleResponse = restTemplate.exchange(
                "/api/v1/nodes/register",
                HttpMethod.POST,
                new HttpEntity<>(badRole, nodeHeaders(token)),
                ApiError.class);
        assertThat(badRoleResponse.getStatusCode()).isEqualTo(HttpStatus.valueOf(422));

        // 校验失败不消费令牌，合法注册仍可使用同一令牌。
        ResponseEntity<String> registered = restTemplate.exchange(
                "/api/v1/nodes/register",
                HttpMethod.POST,
                new HttpEntity<>(register, nodeHeaders(token)),
                String.class);
        assertThat(registered.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        String nodeToken = JSON.readTree(registered.getBody()).get("nodeToken").asString();

        Map<String, Object> wrongNode = new LinkedHashMap<>();
        wrongNode.put("nodeId", "node-other");
        wrongNode.put("agentVersion", "1.0.0");
        ResponseEntity<ApiError> mismatch = restTemplate.exchange(
                "/api/v1/nodes:heartbeat",
                HttpMethod.POST,
                new HttpEntity<>(wrongNode, nodeHeaders(nodeToken)),
                ApiError.class);
        assertThat(mismatch.getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
    }

    @Test
    void nodeHealthSnapshotRequiresNodeTokenAndScopesToRegion() {
        String nodeId = "node-health-" + SEQ.incrementAndGet();
        Map<String, Object> tokenRequest = new LinkedHashMap<>();
        tokenRequest.put("ttlSeconds", 300);
        tokenRequest.put("note", "健康快照测试");
        ResponseEntity<String> issued = restTemplate.exchange(
                "/api/v1/nodes/registration-tokens",
                HttpMethod.POST,
                new HttpEntity<>(tokenRequest, jsonHeaders("ADMIN", TENANT_ID, REGION_ID)),
                String.class);
        assertThat(issued.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        String registrationToken = JSON.readTree(issued.getBody()).get("token").asString();

        Map<String, Object> register = new LinkedHashMap<>();
        register.put("nodeId", nodeId);
        register.put("role", "DATA_PLANE");
        register.put("agentVersion", "1.0.0");
        ResponseEntity<String> registered = restTemplate.exchange(
                "/api/v1/nodes/register",
                HttpMethod.POST,
                new HttpEntity<>(register, nodeHeaders(registrationToken)),
                String.class);
        assertThat(registered.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        String nodeToken = JSON.readTree(registered.getBody()).get("nodeToken").asString();

        ResponseEntity<String> health = restTemplate.exchange(
                "/api/v1/nodes:health",
                HttpMethod.GET,
                new HttpEntity<>(nodeHeaders(nodeToken)),
                String.class);
        assertThat(health.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(health.getHeaders().getCacheControl()).contains("no-store");
        assertThat(health.getBody()).contains(nodeId).doesNotContain(nodeToken).doesNotContain("tokenHash");
        JsonNode items = JSON.readTree(health.getBody()).get("items");
        assertThat(items.isArray()).isTrue();
        boolean found = false;
        for (JsonNode item : items) {
            if (nodeId.equals(item.get("nodeId").asString())) {
                found = true;
            }
        }
        assertThat(found).isTrue();

        ResponseEntity<ApiError> missingToken = restTemplate.exchange(
                "/api/v1/nodes:health",
                HttpMethod.GET,
                new HttpEntity<>(nodeHeaders(null)),
                ApiError.class);
        assertThat(missingToken.getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        assertThat(missingToken.getBody().code()).isEqualTo("AUTH_401");

        ResponseEntity<ApiError> invalidToken = restTemplate.exchange(
                "/api/v1/nodes:health",
                HttpMethod.GET,
                new HttpEntity<>(nodeHeaders("invalid-node-token")),
                ApiError.class);
        assertThat(invalidToken.getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        assertThat(invalidToken.getBody().code()).isEqualTo("AUTH_401");

        // 业务身份请求头不得绕过节点令牌校验（节点内部端点不对门户身份开放）。
        ResponseEntity<ApiError> forgedIdentity = restTemplate.exchange(
                "/api/v1/nodes:health",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", TENANT_ID, REGION_ID)),
                ApiError.class);
        assertThat(forgedIdentity.getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
    }

    private static HttpHeaders nodeHeaders(String nodeToken) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        if (nodeToken != null) {
            headers.set("X-Node-Token", nodeToken);
        }
        headers.set("X-Request-Id", "node-test-" + SEQ.incrementAndGet());
        return headers;
    }

    private static HttpHeaders headers(String roles, UUID tenantId, UUID regionId) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set("X-Tenant-Id", tenantId.toString());
        headers.set("X-Region-Id", regionId.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("Idempotency-Key", "node-test-" + SEQ.incrementAndGet());
        return headers;
    }

    private static HttpHeaders jsonHeaders(String roles, UUID tenantId, UUID regionId) {
        HttpHeaders headers = headers(roles, tenantId, regionId);
        headers.setContentType(MediaType.APPLICATION_JSON);
        return headers;
    }
}
