package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.audit.AuditRecord;
import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.security.TenantContextFilter;
import java.util.List;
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
import org.springframework.test.context.ActiveProfiles;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
@ActiveProfiles("demo")
class DemoAuditControllerIntegrationTest {

    private static final UUID TENANT = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION = UUID.fromString("22222222-2222-4222-8222-222222222222");

    @Autowired
    private TestRestTemplate restTemplate;

    @Autowired
    private InMemoryAuditSink auditSink;

    @BeforeEach
    void clear() {
        auditSink.clear();
    }

    @Test
    void recordsEnforcementAuditAndExposesItToQuery() {
        String body = """
                {"action":"enforcement.block","resource":"device:abc","beforeState":"absent",
                 "afterState":"SUCCEEDED","decision":"ALLOW","reason":"readback matched"}
                """;

        ResponseEntity<String> recorded = restTemplate.exchange(
                "/api/v1/demo/audit",
                HttpMethod.POST,
                new HttpEntity<>(body, jsonHeaders("ADMIN", "e2e-runner", "e2e-req-1")),
                String.class);

        assertThat(recorded.getStatusCode()).isEqualTo(HttpStatus.ACCEPTED);
        assertThat(recorded.getBody()).contains("\"recorded\":true");

        List<AuditRecord> records = auditSink.records(TENANT, REGION);
        assertThat(records).singleElement().satisfies(record -> {
            assertThat(record.action()).isEqualTo("enforcement.block");
            assertThat(record.resource()).isEqualTo("device:abc");
            assertThat(record.actor()).isEqualTo("e2e-runner");
            assertThat(record.afterState()).isEqualTo("SUCCEEDED");
            assertThat(record.decision()).isEqualTo("ALLOW");
            assertThat(record.requestId()).isEqualTo("e2e-req-1");
        });

        ResponseEntity<String> queried = restTemplate.exchange(
                "/api/v1/audit?action=enforcement.block",
                HttpMethod.GET,
                new HttpEntity<>(null, jsonHeaders("AUDITOR", "e2e-auditor", "e2e-req-2")),
                String.class);
        assertThat(queried.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(queried.getBody()).contains("\"total\":1").contains("enforcement.block");
    }

    @Test
    void redactsL3InAuditRecordsAndQueryResponse() {
        String body = """
                {"action":"enforcement.block","resource":"device:00:ee:dd:cc:bb:aa",
                 "beforeState":"src 10.1.2.3 mac 00:11:22:33:44:55",
                 "afterState":"dst 10.9.8.7 mac 00:aa:bb:cc:dd:ee",
                 "decision":"ALLOW","reason":"host 10.0.0.9 changed to 00:aa:bb:cc:dd:ee"}
                """;

        ResponseEntity<String> recorded = restTemplate.exchange(
                "/api/v1/demo/audit",
                HttpMethod.POST,
                new HttpEntity<>(body, jsonHeaders("ADMIN", "e2e-runner", "e2e-req-l3")),
                String.class);
        assertThat(recorded.getStatusCode()).isEqualTo(HttpStatus.ACCEPTED);

        assertThat(auditSink.records(TENANT, REGION)).singleElement().satisfies(record -> {
            assertThat(record.beforeState()).contains("10.1.x.x", "00:11:22:xx:xx:xx");
            assertThat(record.afterState()).contains("10.9.x.x", "00:aa:bb:xx:xx:xx");
            assertThat(record.reason()).contains("10.0.x.x", "00:aa:bb:xx:xx:xx");
        });

        ResponseEntity<String> queried = restTemplate.exchange(
                "/api/v1/audit?action=enforcement.block",
                HttpMethod.GET,
                new HttpEntity<>(null, jsonHeaders("AUDITOR", "e2e-auditor", "e2e-req-l3-read")),
                String.class);
        assertThat(queried.getStatusCode()).isEqualTo(HttpStatus.OK);
        for (String plaintext : new String[]{
                "10.1.2.3", "10.9.8.7", "10.0.0.9",
                "00:11:22:33:44:55", "00:aa:bb:cc:dd:ee", "00:ee:dd:cc:bb:aa"}) {
            assertThat(queried.getBody()).doesNotContain(plaintext);
        }
        assertThat(queried.getBody()).contains("10.1.x.x", "00:11:22:xx:xx:xx");
    }

    @Test
    void rejectsWithoutEnforcementPermission() {
        String body = "{\"action\":\"enforcement.block\",\"resource\":\"device:abc\"}";

        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/demo/audit",
                HttpMethod.POST,
                new HttpEntity<>(body, jsonHeaders("VIEWER", "viewer", "e2e-req-3")),
                String.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(auditSink.records(TENANT, REGION))
                .anySatisfy(record -> assertThat(record.decision()).isEqualTo("DENY"));
    }

    private static HttpHeaders jsonHeaders(String roles, String user, String requestId) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.setAccept(List.of(MediaType.APPLICATION_JSON));
        headers.set(TenantContextFilter.HEADER_TENANT, TENANT.toString());
        headers.set(TenantContextFilter.HEADER_REGION, REGION.toString());
        headers.set(TenantContextFilter.HEADER_ROLES, roles);
        headers.set(TenantContextFilter.HEADER_USER, user);
        headers.set(TenantContextFilter.HEADER_REQUEST_ID, requestId);
        return headers;
    }
}
