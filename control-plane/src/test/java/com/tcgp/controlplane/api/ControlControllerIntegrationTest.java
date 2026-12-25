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
class ControlControllerIntegrationTest {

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
    void emergencyStopLifecycleScopesAuditAndIsolation() {
        Map<String, Object> regionStop = request("REGION", true);
        regionStop.put("regionId", REGION_ID.toString());
        ResponseEntity<String> engaged = post(regionStop, "ADMIN", TENANT_ID, REGION_ID);
        assertThat(engaged.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode engagedBody = JSON.readTree(engaged.getBody());
        JsonNode effective = engagedBody.get("effective");
        assertThat(effective.get("stopped").asBoolean()).isTrue();
        assertThat(effective.get("region").asBoolean()).isTrue();
        assertThat(effective.get("global").asBoolean()).isFalse();
        assertThat(engagedBody.get("items").size()).isEqualTo(1);
        JsonNode stop = engagedBody.get("items").get(0);
        assertThat(stop.get("scope").asString()).isEqualTo("REGION");
        assertThat(stop.get("enabled").asBoolean()).isTrue();
        assertThat(stop.get("version").asInt()).isEqualTo(1);
        assertThat(stop.get("approvalId").asString()).isEqualTo("CHG-2026-001");
        assertThat(stop.get("approvedBy").asString()).isEqualTo("reviewer-b");

        Map<String, Object> groupStop = request("DEVICE_GROUP", true);
        groupStop.put("deviceGroup", "office");
        ResponseEntity<String> groupEngaged = post(groupStop, "ADMIN", TENANT_ID, REGION_ID);
        assertThat(groupEngaged.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode groupBody = JSON.readTree(groupEngaged.getBody());
        assertThat(groupBody.get("effective").get("deviceGroups").toString()).contains("office");
        assertThat(groupBody.get("items").size()).isEqualTo(2);

        ResponseEntity<String> status = restTemplate.exchange(
                "/api/v1/control/emergency-stop",
                HttpMethod.GET,
                new HttpEntity<>(headers("OPERATOR", TENANT_ID, REGION_ID)),
                String.class);
        assertThat(status.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(status.getBody()).contains("office").contains("CHG-2026-001");

        Map<String, Object> release = request("REGION", false);
        ResponseEntity<String> released = post(release, "ADMIN", TENANT_ID, REGION_ID);
        assertThat(released.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode releasedBody = JSON.readTree(released.getBody());
        assertThat(releasedBody.get("effective").get("region").asBoolean()).isFalse();
        assertThat(releasedBody.get("effective").get("deviceGroups").toString()).contains("office");
        assertThat(releasedBody.get("effective").get("stopped").asBoolean()).isTrue();
        assertThat(releasedBody.get("items").size()).isEqualTo(2);
        JsonNode regionItem = releasedBody.get("items").get(0);
        if (!"REGION".equals(regionItem.get("scope").asString())) {
            regionItem = releasedBody.get("items").get(1);
        }
        assertThat(regionItem.get("enabled").asBoolean()).isFalse();
        assertThat(regionItem.get("version").asInt()).isEqualTo(2);

        // 其他区域不可见当前区域开关；其他租户隔离且解除不存在的开关返回 404。
        ResponseEntity<String> otherRegion = restTemplate.exchange(
                "/api/v1/control/emergency-stop",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", TENANT_ID, OTHER_REGION_ID)),
                String.class);
        assertThat(otherRegion.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(otherRegion.getBody()).get("items").size()).isZero();
        assertThat(JSON.readTree(otherRegion.getBody()).get("effective").get("stopped").asBoolean())
                .isFalse();

        ResponseEntity<String> otherTenant = restTemplate.exchange(
                "/api/v1/control/emergency-stop",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", OTHER_TENANT_ID, REGION_ID)),
                String.class);
        assertThat(otherTenant.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(otherTenant.getBody()).get("items").size()).isZero();

        ResponseEntity<ApiError> missing = restTemplate.exchange(
                "/api/v1/control/emergency-stop",
                HttpMethod.POST,
                new HttpEntity<>(release, jsonHeaders("ADMIN", OTHER_TENANT_ID, REGION_ID)),
                ApiError.class);
        assertThat(missing.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        assertThat(missing.getBody().code()).isEqualTo("RES_404");

        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("control.emergency_stop.engage");
            assertThat(event.resource()).startsWith("emergency-stop:");
            assertThat(event.afterState()).contains("scope=REGION").contains("enabled=true")
                    .contains("version=1").contains("approvalId=CHG-2026-001");
        });
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("control.emergency_stop.release");
            assertThat(event.beforeState()).contains("enabled=true");
            assertThat(event.afterState()).contains("scope=REGION").contains("enabled=false")
                    .contains("version=2");
        });
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("control.emergency_stop.engage");
            assertThat(event.afterState()).contains("deviceGroup=office");
        });
    }

    @Test
    void globalStopRequiresAdminAndValidationAndPermissions() {
        Map<String, Object> global = request("GLOBAL", true);
        ResponseEntity<ApiError> operatorGlobal = restTemplate.exchange(
                "/api/v1/control/emergency-stop",
                HttpMethod.POST,
                new HttpEntity<>(global, jsonHeaders("OPERATOR", TENANT_ID, REGION_ID)),
                ApiError.class);
        assertThat(operatorGlobal.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(operatorGlobal.getBody().code()).isEqualTo("AUTHZ_403");

        ResponseEntity<ApiError> viewerStatus = restTemplate.exchange(
                "/api/v1/control/emergency-stop",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", TENANT_ID, REGION_ID)),
                ApiError.class);
        assertThat(viewerStatus.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        Map<String, Object> withRegion = new LinkedHashMap<>(global);
        withRegion.put("regionId", REGION_ID.toString());
        assertThat(post(withRegion, "ADMIN", TENANT_ID, REGION_ID).getStatusCode())
                .isEqualTo(HttpStatus.valueOf(422));

        Map<String, Object> sameApprover = new LinkedHashMap<>(global);
        sameApprover.put("secondApprover", "test-admin");
        assertThat(post(sameApprover, "ADMIN", TENANT_ID, REGION_ID).getStatusCode())
                .isEqualTo(HttpStatus.valueOf(422));

        Map<String, Object> noApproval = new LinkedHashMap<>(global);
        noApproval.remove("approvalId");
        assertThat(post(noApproval, "ADMIN", TENANT_ID, REGION_ID).getStatusCode())
                .isEqualTo(HttpStatus.valueOf(422));

        Map<String, Object> badGroup = request("DEVICE_GROUP", true);
        badGroup.put("deviceGroup", "bad group");
        assertThat(post(badGroup, "ADMIN", TENANT_ID, REGION_ID).getStatusCode())
                .isEqualTo(HttpStatus.valueOf(422));

        Map<String, Object> crossRegion = request("REGION", true);
        crossRegion.put("regionId", OTHER_REGION_ID.toString());
        ResponseEntity<ApiError> cross = restTemplate.exchange(
                "/api/v1/control/emergency-stop",
                HttpMethod.POST,
                new HttpEntity<>(crossRegion, jsonHeaders("ADMIN", TENANT_ID, REGION_ID)),
                ApiError.class);
        assertThat(cross.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(cross.getBody().code()).isEqualTo("AUTHZ_403");

        ResponseEntity<String> globalEngaged = post(global, "ADMIN", TENANT_ID, REGION_ID);
        assertThat(globalEngaged.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode body = JSON.readTree(globalEngaged.getBody());
        assertThat(body.get("effective").get("global").asBoolean()).isTrue();
        assertThat(body.get("effective").get("stopped").asBoolean()).isTrue();
        JsonNode globalItem = null;
        for (JsonNode item : body.get("items")) {
            if ("GLOBAL".equals(item.get("scope").asString())) {
                globalItem = item;
            }
        }
        assertThat(globalItem).isNotNull();
        assertThat(globalItem.get("regionId").asString())
                .isEqualTo("00000000-0000-0000-0000-000000000000");

        ResponseEntity<String> otherRegion = restTemplate.exchange(
                "/api/v1/control/emergency-stop",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", TENANT_ID, OTHER_REGION_ID)),
                String.class);
        assertThat(JSON.readTree(otherRegion.getBody()).get("effective").get("global").asBoolean())
                .isTrue();
        assertThat(JSON.readTree(otherRegion.getBody()).get("effective").get("stopped").asBoolean())
                .isTrue();
        ResponseEntity<String> otherTenant = restTemplate.exchange(
                "/api/v1/control/emergency-stop",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", OTHER_TENANT_ID, REGION_ID)),
                String.class);
        assertThat(JSON.readTree(otherTenant.getBody()).get("effective").get("stopped").asBoolean())
                .isFalse();
    }

    @Test
    void readOnlyAndRegionShedModesFreezeWritesAndAudit_STD_SEC_01() {
        UUID tenant = UUID.fromString("55555555-5555-4555-8555-555555555555");

        Map<String, Object> operatorGlobal = modeRequest("GLOBAL", true);
        ResponseEntity<String> operatorDenied = postMode(
                "/api/v1/control/read-only", operatorGlobal, "OPERATOR", tenant, REGION_ID);
        assertThat(operatorDenied.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(JSON.readTree(operatorDenied.getBody()).get("code").asString()).isEqualTo("AUTHZ_403");

        ResponseEntity<String> readOnlyEngaged = postMode(
                "/api/v1/control/read-only", modeRequest("REGION", true), "ADMIN", tenant, REGION_ID);
        assertThat(readOnlyEngaged.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode readOnlyBody = JSON.readTree(readOnlyEngaged.getBody());
        assertThat(readOnlyBody.get("mode").asString()).isEqualTo("READ_ONLY");
        assertThat(readOnlyBody.get("effective").get("active").asBoolean()).isTrue();
        assertThat(readOnlyBody.get("effective").get("region").asBoolean()).isTrue();

        ResponseEntity<String> stopStatus = restTemplate.exchange(
                "/api/v1/control/emergency-stop",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", tenant, REGION_ID)),
                String.class);
        assertThat(JSON.readTree(stopStatus.getBody()).get("readOnly").asBoolean()).isTrue();

        HttpHeaders blockedHeaders = headers("ADMIN", tenant, REGION_ID);
        ResponseEntity<String> blocked = restTemplate.exchange(
                "/api/v1/lists",
                HttpMethod.POST,
                new HttpEntity<>("{\"name\":\"blocked\",\"matchType\":\"EXACT\"}", blockedHeaders),
                String.class);
        assertThat(blocked.getStatusCode()).isEqualTo(HttpStatus.SERVICE_UNAVAILABLE);
        assertThat(blocked.getHeaders().getCacheControl()).contains("no-store");
        assertThat(JSON.readTree(blocked.getBody()).get("code").asString()).isEqualTo("READ_ONLY_MODE");

        ResponseEntity<String> readOnlyReleased = postMode(
                "/api/v1/control/read-only", modeRequest("REGION", false), "ADMIN", tenant, REGION_ID);
        assertThat(readOnlyReleased.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(readOnlyReleased.getBody()).get("effective").get("active").asBoolean())
                .isFalse();
        ResponseEntity<String> stopStatusAfter = restTemplate.exchange(
                "/api/v1/control/emergency-stop",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", tenant, REGION_ID)),
                String.class);
        assertThat(JSON.readTree(stopStatusAfter.getBody()).get("readOnly").asBoolean()).isFalse();

        ResponseEntity<String> shedGlobal = postMode(
                "/api/v1/control/region-shed", modeRequest("GLOBAL", true), "ADMIN", tenant, REGION_ID);
        assertThat(shedGlobal.getStatusCode()).isEqualTo(HttpStatus.valueOf(422));

        ResponseEntity<String> shedEngaged = postMode(
                "/api/v1/control/region-shed", modeRequest("REGION", true), "OPERATOR", tenant, REGION_ID);
        assertThat(shedEngaged.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode shedBody = JSON.readTree(shedEngaged.getBody());
        assertThat(shedBody.get("mode").asString()).isEqualTo("REGION_SHED");
        assertThat(shedBody.get("effective").get("active").asBoolean()).isTrue();
        ResponseEntity<String> shedStatus = restTemplate.exchange(
                "/api/v1/control/emergency-stop",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", tenant, REGION_ID)),
                String.class);
        assertThat(JSON.readTree(shedStatus.getBody()).get("regionShed").asBoolean()).isTrue();

        ResponseEntity<String> shedReleased = postMode(
                "/api/v1/control/region-shed", modeRequest("REGION", false), "OPERATOR", tenant, REGION_ID);
        assertThat(shedReleased.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(shedReleased.getBody()).get("effective").get("active").asBoolean())
                .isFalse();
        ResponseEntity<String> shedReleaseAgain = postMode(
                "/api/v1/control/region-shed", modeRequest("REGION", false), "OPERATOR", tenant, REGION_ID);
        assertThat(shedReleaseAgain.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(shedReleaseAgain.getBody()).get("effective").get("active").asBoolean())
                .isFalse();

        Map<String, Object> crossRegion = modeRequest("REGION", true);
        crossRegion.put("regionId", OTHER_REGION_ID.toString());
        ResponseEntity<String> cross = postMode(
                "/api/v1/control/region-shed", crossRegion, "ADMIN", tenant, REGION_ID);
        assertThat(cross.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("control.read_only.engage");
            assertThat(event.resource()).startsWith("read-only:");
            assertThat(event.afterState()).contains("mode=READ_ONLY").contains("enabled=true");
        });
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("control.read_only.blocked");
            assertThat(event.decision()).isEqualTo("DENY");
            assertThat(event.reason()).isEqualTo("READ_ONLY_MODE");
        });
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("control.read_only.release");
        });
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("control.region_shed.engage");
            assertThat(event.resource()).startsWith("region-shed:");
        });
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("control.region_shed.release");
        });
    }

    private ResponseEntity<String> postMode(
            String path, Map<String, Object> body, String roles, UUID tenantId, UUID regionId) {
        return restTemplate.exchange(
                path,
                HttpMethod.POST,
                new HttpEntity<>(body, jsonHeaders(roles, tenantId, regionId)),
                String.class);
    }

    private static Map<String, Object> modeRequest(String scope, boolean enabled) {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("scope", scope);
        body.put("enabled", enabled);
        body.put("reason", "演练应急模式");
        body.put("approvalId", "CHG-2026-002");
        body.put("secondApprover", "reviewer-b");
        return body;
    }

    private static Map<String, Object> request(String scope, boolean enabled) {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("scope", scope);
        body.put("enabled", enabled);
        body.put("reason", "演练急停开关");
        body.put("approvalId", "CHG-2026-001");
        body.put("secondApprover", "reviewer-b");
        return body;
    }

    private ResponseEntity<String> post(
            Map<String, Object> body, String roles, UUID tenantId, UUID regionId) {
        return restTemplate.exchange(
                "/api/v1/control/emergency-stop",
                HttpMethod.POST,
                new HttpEntity<>(body, jsonHeaders(roles, tenantId, regionId)),
                String.class);
    }

    private static HttpHeaders headers(String roles, UUID tenantId, UUID regionId) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set("X-Tenant-Id", tenantId.toString());
        headers.set("X-Region-Id", regionId.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("Idempotency-Key", "control-stop-" + SEQ.incrementAndGet());
        return headers;
    }

    private static HttpHeaders jsonHeaders(String roles, UUID tenantId, UUID regionId) {
        HttpHeaders headers = headers(roles, tenantId, regionId);
        headers.setContentType(MediaType.APPLICATION_JSON);
        return headers;
    }
}
