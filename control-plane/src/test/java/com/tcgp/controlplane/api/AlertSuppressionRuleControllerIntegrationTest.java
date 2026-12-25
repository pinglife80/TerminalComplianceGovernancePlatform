package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import java.util.LinkedHashMap;
import java.util.List;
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
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import org.springframework.test.context.bean.override.mockito.MockitoSpyBean;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class AlertSuppressionRuleControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final String DEVICE_HASH = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef";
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
    void listCreateDeleteRequirePermissionsValidateAndAuditFR_ALT_03() {
        Map<String, Object> rule = new LinkedHashMap<>();
        rule.put("suppressionId", "sup-0123456789abcdef");
        rule.put("name", "office-rule-suppression");
        rule.put("deviceIdHash", DEVICE_HASH);
        rule.put("ruleId", "R-USB-001");
        rule.put("actionType", "BLOCK");
        rule.put("enabled", true);
        rule.put("createdBy", "operator-1");
        when(dataPlaneClient.listAlertSuppressionRules(any(), eq(TENANT_ID), eq(REGION_ID)))
                .thenReturn(Map.of("items", List.of(rule), "total", 1));

        ResponseEntity<String> listed = restTemplate.exchange(
                "/api/v1/alert-suppression-rules",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(listed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(listed.getBody()).contains("sup-0123456789abcdef").contains("office-rule-suppression");
        verify(dataPlaneClient).listAlertSuppressionRules(any(), eq(TENANT_ID), eq(REGION_ID));

        Map<String, Object> body = new LinkedHashMap<>();
        body.put("name", "office-rule-suppression");
        body.put("deviceIdHash", DEVICE_HASH.toUpperCase());
        body.put("ruleId", "R-USB-001");
        body.put("actionType", "block");
        body.put("sources", List.of("CAPACITY"));
        body.put("levels", List.of("HIGH"));
        body.put("kinds", List.of("INGEST_DEAD_LETTER"));
        body.put("startsAt", "2026-12-24T09:00:00Z");
        body.put("endsAt", "2026-12-24T11:00:00Z");
        body.put("note", "变更窗口");
        @SuppressWarnings("unchecked")
        org.mockito.ArgumentCaptor<Map<String, Object>> bodyCaptor =
                org.mockito.ArgumentCaptor.forClass(Map.class);
        when(dataPlaneClient.createAlertSuppressionRule(
                        any(), eq(TENANT_ID), eq(REGION_ID), bodyCaptor.capture()))
                .thenReturn(rule);
        ResponseEntity<String> created = restTemplate.exchange(
                "/api/v1/alert-suppression-rules",
                HttpMethod.POST,
                new HttpEntity<>(body, jsonHeaders("OPERATOR")),
                String.class);
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        assertThat(created.getBody()).contains("sup-0123456789abcdef");
        assertThat(bodyCaptor.getValue())
                .containsEntry("name", "office-rule-suppression")
                .containsEntry("deviceIdHash", DEVICE_HASH)
                .containsEntry("ruleId", "R-USB-001")
                .containsEntry("actionType", "BLOCK")
                .containsEntry("startsAt", "2026-12-24T09:00:00Z")
                .containsEntry("endsAt", "2026-12-24T11:00:00Z")
                .containsEntry("note", "变更窗口");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("alert.suppression_rule.create");
            assertThat(event.resource()).isEqualTo("alert-suppression-rule:sup-0123456789abcdef");
            assertThat(event.afterState()).contains("name=office-rule-suppression")
                    .contains("deviceDimension=true").contains("ruleId=R-USB-001")
                    .contains("actionType=BLOCK").contains("enabled=true");
        });

        ResponseEntity<String> viewerDenied = restTemplate.exchange(
                "/api/v1/alert-suppression-rules",
                HttpMethod.POST,
                new HttpEntity<>(body, jsonHeaders("VIEWER")),
                String.class);
        assertThat(viewerDenied.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(viewerDenied.getBody()).contains("AUTHZ_403");

        // 校验至少一个维度、窗口成对与跨度、设备摘要格式。
        ResponseEntity<String> noDimension = restTemplate.exchange(
                "/api/v1/alert-suppression-rules",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("name", "invalid"), jsonHeaders("OPERATOR")),
                String.class);
        assertThat(noDimension.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<String> halfWindow = restTemplate.exchange(
                "/api/v1/alert-suppression-rules",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("name", "invalid", "ruleId", "R-1",
                        "startsAt", "2026-12-24T09:00:00Z"), jsonHeaders("OPERATOR")),
                String.class);
        assertThat(halfWindow.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<String> tooLong = restTemplate.exchange(
                "/api/v1/alert-suppression-rules",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("name", "invalid", "ruleId", "R-1",
                        "startsAt", "2026-12-24T09:00:00Z",
                        "endsAt", "2027-02-24T09:00:00Z"), jsonHeaders("OPERATOR")),
                String.class);
        assertThat(tooLong.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<String> badHash = restTemplate.exchange(
                "/api/v1/alert-suppression-rules",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("name", "invalid", "deviceIdHash", "not-hex"),
                        jsonHeaders("OPERATOR")),
                String.class);
        assertThat(badHash.getStatusCode().value()).isEqualTo(422);

        when(dataPlaneClient.deleteAlertSuppressionRule(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq("sup-0123456789abcdef")))
                .thenReturn(Map.of("deleted", true, "suppressionId", "sup-0123456789abcdef"));
        ResponseEntity<String> deleted = restTemplate.exchange(
                "/api/v1/alert-suppression-rules/sup-0123456789abcdef",
                HttpMethod.DELETE,
                new HttpEntity<>(headers("ADMIN")),
                String.class);
        assertThat(deleted.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(deleted.getBody()).contains("\"deleted\":true");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("alert.suppression_rule.delete");
            assertThat(event.resource()).isEqualTo("alert-suppression-rule:sup-0123456789abcdef");
        });

        ResponseEntity<String> deleteForbidden = restTemplate.exchange(
                "/api/v1/alert-suppression-rules/sup-0123456789abcdef",
                HttpMethod.DELETE,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(deleteForbidden.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        ResponseEntity<String> badId = restTemplate.exchange(
                "/api/v1/alert-suppression-rules/bad%20id",
                HttpMethod.DELETE,
                new HttpEntity<>(headers("ADMIN")),
                String.class);
        assertThat(badId.getStatusCode().value()).isEqualTo(422);
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", REGION_ID.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("Idempotency-Key", "suppression-test-" + SEQ.incrementAndGet());
        return headers;
    }

    private static HttpHeaders jsonHeaders(String roles) {
        HttpHeaders headers = headers(roles);
        headers.setContentType(MediaType.APPLICATION_JSON);
        return headers;
    }
}
