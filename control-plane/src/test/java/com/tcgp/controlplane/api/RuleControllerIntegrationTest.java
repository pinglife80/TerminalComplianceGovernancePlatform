package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.api.RuleController.RuleValidationResponse;
import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.rule.RuleImpactService;
import com.tcgp.controlplane.rule.RuleRegressionService.RegressionReport;
import com.tcgp.controlplane.security.AccessDeniedException;
import com.tcgp.controlplane.security.TenantContextFilter;
import java.util.UUID;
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
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ArrayNode;
import tools.jackson.databind.node.ObjectNode;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class RuleControllerIntegrationTest {

    private static final UUID TENANT_A = UUID.fromString("11111111-1111-1111-1111-111111111111");
    private static final UUID TENANT_B = UUID.fromString("22222222-2222-2222-2222-222222222222");
    private static final UUID REGION_A = UUID.fromString("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa");
    private static final ObjectMapper MAPPER = new ObjectMapper();

    @Autowired
    private TestRestTemplate restTemplate;

    @Autowired
    private InMemoryAuditSink auditSink;

    @BeforeEach
    void clearAudit() {
        auditSink.clear();
    }

    @Test
    void validRuleReturns200() {
        ResponseEntity<RuleValidationResponse> response = validate(baseRuleJson(), "ADMIN");

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().valid()).isTrue();
        assertThat(response.getBody().errors()).isEmpty();
    }

    @Test
    void invalidRuleReturns422WithFieldErrors() {
        String rule = baseRuleJson().replace("\"device.type\"", "\"device.unknown\"");

        ResponseEntity<RuleValidationResponse> response = validate(rule, "ADMIN");

        assertThat(response.getStatusCode().value()).isEqualTo(422);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().valid()).isFalse();
        assertThat(response.getBody().errors()).isNotEmpty();
        assertThat(response.getBody().errors().get(0).path()).contains("when");
    }

    @Test
    void viewerCannotValidateRules() {
        ResponseEntity<ApiError> response = restTemplate.exchange(
                "/api/v1/rules:validate",
                HttpMethod.POST,
                new HttpEntity<>(baseRuleJson(), headers("VIEWER")),
                ApiError.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("AUTHZ_403");
    }

    @Test
    void missingRolesIsForbidden() {
        ResponseEntity<ApiError> response = restTemplate.exchange(
                "/api/v1/rules:validate",
                HttpMethod.POST,
                new HttpEntity<>(baseRuleJson(), headers(null)),
                ApiError.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("AUTHZ_403");
    }

    @Test
    void crossTenantScopeIsForbiddenAndAudited() {
        String rule = baseRuleJson().replace(
                "\"tenant\": \"*\"", "\"tenant\": \"" + TENANT_B + "\"");

        ResponseEntity<ApiError> response = restTemplate.exchange(
                "/api/v1/rules:validate",
                HttpMethod.POST,
                new HttpEntity<>(rule, headers("ADMIN")),
                ApiError.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("AUTHZ_403");
        assertThat(auditSink.events()).singleElement().satisfies(event -> {
            assertThat(event.tenantId()).isEqualTo(TENANT_A);
            assertThat(event.resource()).isEqualTo("rule:write");
            assertThat(event.decision()).isEqualTo("DENY");
            assertThat(event.reason()).isEqualTo(AccessDeniedException.DATA_SCOPE_MISMATCH);
        });
    }

    @Test
    void regressionReturnsDiffReport() throws Exception {
        ResponseEntity<RegressionReport> response = restTemplate.exchange(
                "/api/v1/rules:regression",
                HttpMethod.POST,
                new HttpEntity<>(regressionBody(baseRuleJson()), headers("ADMIN")),
                RegressionReport.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().ruleId()).isEqualTo("R-USB-001");
        assertThat(response.getBody().total()).isEqualTo(3);
        assertThat(response.getBody().passed()).isEqualTo(2);
        assertThat(response.getBody().failed()).isEqualTo(1);
        assertThat(response.getBody().diffs()).anySatisfy(diff -> {
            assertThat(diff.sample()).isEqualTo("期望错误");
            assertThat(diff.path()).isEqualTo("verdict");
        });
    }

    @Test
    void regressionWithInvalidRuleReturns422() throws Exception {
        String rule = baseRuleJson().replace("\"device.type\"", "\"device.unknown\"");

        ResponseEntity<RuleValidationResponse> response = restTemplate.exchange(
                "/api/v1/rules:regression",
                HttpMethod.POST,
                new HttpEntity<>(regressionBody(rule), headers("ADMIN")),
                RuleValidationResponse.class);

        assertThat(response.getStatusCode().value()).isEqualTo(422);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().errors()).isNotEmpty();
    }

    @Test
    void impactReturnsEstimatedMatchedDevices() throws Exception {
        ResponseEntity<RuleImpactService.ImpactReport> response = restTemplate.exchange(
                "/api/v1/rules:impact",
                HttpMethod.POST,
                new HttpEntity<>(impactBody(baseRuleJson()), headers("ADMIN")),
                RuleImpactService.ImpactReport.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().ruleId()).isEqualTo("R-USB-001");
        assertThat(response.getBody().sampleSize()).isEqualTo(3);
        assertThat(response.getBody().sampledDevices()).isEqualTo(3);
        assertThat(response.getBody().matchedSamples()).isEqualTo(1);
        assertThat(response.getBody().matchedDevices()).isEqualTo(1);
        assertThat(response.getBody().hitRate()).isEqualTo(0.3333);
        assertThat(response.getBody().estimatedDeviceCount()).isEqualTo(100);
        assertThat(response.getBody().totalDevices()).isEqualTo(300);
    }

    @Test
    void impactWithInvalidSamplesReturns422() throws Exception {
        ObjectNode body = (ObjectNode) MAPPER.readTree(impactBody(baseRuleJson()));
        body.putArray("samples");
        ResponseEntity<RuleValidationResponse> response = restTemplate.exchange(
                "/api/v1/rules:impact",
                HttpMethod.POST,
                new HttpEntity<>(body, headers("ADMIN")),
                RuleValidationResponse.class);

        assertThat(response.getStatusCode().value()).isEqualTo(422);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().errors()).anySatisfy(
                error -> assertThat(error.code()).isEqualTo("SAMPLES_REQUIRED"));
    }

    @Test
    void writeRequestRequiresIdempotencyKey() {
        HttpHeaders headers = headers("ADMIN");
        headers.remove("Idempotency-Key");

        ResponseEntity<ApiError> response = restTemplate.exchange(
                "/api/v1/rules:validate",
                HttpMethod.POST,
                new HttpEntity<>(baseRuleJson(), headers),
                ApiError.class);

        assertThat(response.getStatusCode().value()).isEqualTo(422);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("VAL_422");
        assertThat(response.getBody().details()).singleElement()
                .extracting(ApiError.Detail::field)
                .isEqualTo("Idempotency-Key");
    }

    @Test
    void missingTenantContextIsRejected() {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set(TenantContextFilter.HEADER_REGION, REGION_A.toString());
        headers.set(TenantContextFilter.HEADER_ROLES, "ADMIN");

        ResponseEntity<ApiError> response = restTemplate.exchange(
                "/api/v1/rules:validate",
                HttpMethod.POST,
                new HttpEntity<>(baseRuleJson(), headers),
                ApiError.class);

        assertThat(response.getStatusCode().value()).isEqualTo(422);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("TENANT_CONTEXT_REQUIRED");
    }

    private ResponseEntity<RuleValidationResponse> validate(String body, String roles) {
        return restTemplate.exchange(
                "/api/v1/rules:validate",
                HttpMethod.POST,
                new HttpEntity<>(body, headers(roles)),
                RuleValidationResponse.class);
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set(TenantContextFilter.HEADER_TENANT, TENANT_A.toString());
        headers.set(TenantContextFilter.HEADER_REGION, REGION_A.toString());
        headers.set("Idempotency-Key", UUID.randomUUID().toString());
        if (roles != null) {
            headers.set(TenantContextFilter.HEADER_ROLES, roles);
        }
        return headers;
    }

    private static String baseRuleJson() {
        return """
                {
                  "id": "R-USB-001",
                  "name": "未授权 USB 存储设备接入",
                  "version": 1,
                  "dslVersion": 1,
                  "scope": { "tenant": "*", "region": "*", "deviceGroup": "office" },
                  "when": { "all": [
                    { "field": "device.type", "op": "eq", "value": "storage" },
                    { "field": "device.authorized", "op": "eq", "value": false },
                    { "field": "event.type", "op": "eq", "value": "usb.insert" }
                  ] },
                  "risk": "HIGH",
                  "action": { "type": "BLOCK", "target": "device", "requireApproval": true },
                  "window": {
                    "cooldown": "10m",
                    "effective": { "from": "2026-01-01T00:00:00Z", "to": "2027-12-31T23:59:59Z" }
                  }
                }
                """;
    }

    private static String regressionBody(String ruleJson) throws Exception {
        ObjectNode body = MAPPER.createObjectNode();
        body.set("rule", MAPPER.readTree(ruleJson));
        ArrayNode samples = body.putArray("samples");
        samples.add(sample("命中", """
                { "device": { "type": "storage", "authorized": false }, "event": { "type": "usb.insert" } }
                """, "FAIL", "HIGH", "BLOCK"));
        samples.add(sample("不命中", """
                { "device": { "type": "storage", "authorized": true }, "event": { "type": "usb.insert" } }
                """, "PASS", "HIGH", "NONE"));
        samples.add(sample("期望错误", """
                { "device": { "type": "storage" }, "event": { "type": "usb.insert" } }
                """, "PASS", "HIGH", "NONE"));
        return MAPPER.writeValueAsString(body);
    }

    private static String impactBody(String ruleJson) throws Exception {
        ObjectNode body = MAPPER.createObjectNode();
        body.set("rule", MAPPER.readTree(ruleJson));
        ArrayNode samples = body.putArray("samples");
        samples.add(impactSample("sample-dev-1", """
                { "device": { "type": "storage", "authorized": false }, "event": { "type": "usb.insert" } }
                """));
        samples.add(impactSample("sample-dev-2", """
                { "device": { "type": "storage", "authorized": true }, "event": { "type": "usb.insert" } }
                """));
        samples.add(impactSample("sample-dev-3", """
                { "device": { "type": "printer", "authorized": true }, "event": { "type": "usb.insert" } }
                """));
        body.put("totalDevices", 300);
        return MAPPER.writeValueAsString(body);
    }

    private static ObjectNode impactSample(String deviceId, String eventJson) throws Exception {
        ObjectNode sample = MAPPER.createObjectNode();
        sample.put("deviceId", deviceId);
        sample.set("event", MAPPER.readTree(eventJson));
        return sample;
    }

    private static ObjectNode sample(
            String name, String eventJson, String verdict, String risk, String action) {
        ObjectNode sample = MAPPER.createObjectNode();
        sample.put("name", name);
        sample.set("event", MAPPER.readTree(eventJson));
        ObjectNode expected = sample.putObject("expected");
        expected.put("verdict", verdict);
        expected.put("risk", risk);
        expected.put("action", action);
        return sample;
    }
}
