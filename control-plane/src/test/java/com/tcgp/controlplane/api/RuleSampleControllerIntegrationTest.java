package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicInteger;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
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
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import org.springframework.test.context.bean.override.mockito.MockitoSpyBean;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class RuleSampleControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final AtomicInteger SEQ = new AtomicInteger();

    @Autowired
    private TestRestTemplate restTemplate;

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    @MockitoSpyBean(name = "auditChainSink")
    private InMemoryAuditSink auditSink;

    @BeforeEach
    void setUp() {
        auditSink.clear();
    }

    @Test
    @SuppressWarnings("unchecked")
    void extractSamplesForwardsSanitizedBodyAndAudits() {
        when(dataPlaneClient.extractRuleSamples(any(), eq(TENANT_ID), eq(REGION_ID), any()))
                .thenReturn(Map.of(
                        "items", List.of(Map.of(
                                "resultId", "res-1",
                                "ruleId", "R-USB-001",
                                "ruleVersion", "1",
                                "verdict", "FAIL",
                                "riskLevel", "HIGH",
                                "matchedEvidence", List.of("***"),
                                "deviceIdHash", "a".repeat(64),
                                "evaluatedAt", "2026-12-28T10:00:00Z")),
                        "ruleId", "R-USB-001",
                        "verdict", "FAIL",
                        "limit", 50,
                        "returned", 1));
        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/rule-samples:extract",
                HttpMethod.POST,
                new HttpEntity<>(
                        Map.of("ruleId", " R-USB-001 ", "verdict", "fail", "limit", 50, "l3Plain", "x"),
                        headers("OPERATOR")),
                String.class);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).contains("res-1").contains("\"returned\":1");
        ArgumentCaptor<Map<String, Object>> captor = ArgumentCaptor.forClass(Map.class);
        verify(dataPlaneClient).extractRuleSamples(
                any(), eq(TENANT_ID), eq(REGION_ID), captor.capture());
        assertThat(captor.getValue())
                .containsEntry("ruleId", "R-USB-001")
                .containsEntry("verdict", "fail")
                .containsEntry("limit", 50)
                .doesNotContainKey("l3Plain");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("rule.sample.extract");
            assertThat(event.resource()).isEqualTo("rule:R-USB-001");
            assertThat(event.afterState()).contains("verdict=fail")
                    .contains("limit=50")
                    .contains("returned=1");
        });
    }

    @Test
    void extractSamplesValidationAndIdempotency() {
        ResponseEntity<String> missingRule = restTemplate.exchange(
                "/api/v1/rule-samples:extract",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("limit", 10), headers("ADMIN")),
                String.class);
        assertThat(missingRule.getStatusCode().value()).isEqualTo(422);

        ResponseEntity<String> badLimit = restTemplate.exchange(
                "/api/v1/rule-samples:extract",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("ruleId", "R-USB-001", "limit", 0), headers("ADMIN")),
                String.class);
        assertThat(badLimit.getStatusCode().value()).isEqualTo(422);

        HttpHeaders noKey = headers("ADMIN");
        noKey.remove("Idempotency-Key");
        ResponseEntity<String> missingKey = restTemplate.exchange(
                "/api/v1/rule-samples:extract",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("ruleId", "R-USB-001"), noKey),
                String.class);
        assertThat(missingKey.getStatusCode().value()).isEqualTo(422);
        assertThat(missingKey.getBody()).contains("Idempotency-Key");
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", REGION_ID.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("Idempotency-Key", "rule-sample-test-" + SEQ.incrementAndGet());
        return headers;
    }
}
