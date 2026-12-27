package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.AuditHashChain;
import com.tcgp.controlplane.audit.AuditRecord;
import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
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
import org.springframework.test.context.bean.override.mockito.MockitoBean;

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

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    @BeforeEach
    void clear() {
        auditSink.clear();
        when(dataPlaneClient.listAuditRecords(
                        any(), any(), any(), anyInt(), anyInt(), any(), any(), any(), any(), any(), any(), any(), any(), any()))
                .thenReturn(new DataPlaneClient.DataPlanePage<>(List.of(), 1, 200, 0));
        when(dataPlaneClient.verifyAuditChain(any(), any(), any()))
                .thenReturn(new DataPlaneClient.RegionAuditChainVerification(
                        true, "region:" + REGION, 0, AuditHashChain.GENESIS_HASH, List.of()));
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
                {"action":"enforcement.block","resource":"device:00:00:5e:00:53:03",
                 "beforeState":"src 192.0.2.3 mac 00:00:5e:00:53:01",
                 "afterState":"dst 192.0.2.7 mac 00:00:5e:00:53:02",
                 "decision":"ALLOW","reason":"host 192.0.2.9 changed to 00:00:5e:00:53:02"}
                """;

        ResponseEntity<String> recorded = restTemplate.exchange(
                "/api/v1/demo/audit",
                HttpMethod.POST,
                new HttpEntity<>(body, jsonHeaders("ADMIN", "e2e-runner", "e2e-req-l3")),
                String.class);
        assertThat(recorded.getStatusCode()).isEqualTo(HttpStatus.ACCEPTED);

        assertThat(auditSink.records(TENANT, REGION)).singleElement().satisfies(record -> {
            assertThat(record.beforeState()).contains("192.0.x.x", "00:00:5e:xx:xx:xx");
            assertThat(record.afterState()).contains("192.0.x.x", "00:00:5e:xx:xx:xx");
            assertThat(record.reason()).contains("192.0.x.x", "00:00:5e:xx:xx:xx");
        });

        ResponseEntity<String> queried = restTemplate.exchange(
                "/api/v1/audit?action=enforcement.block",
                HttpMethod.GET,
                new HttpEntity<>(null, jsonHeaders("AUDITOR", "e2e-auditor", "e2e-req-l3-read")),
                String.class);
        assertThat(queried.getStatusCode()).isEqualTo(HttpStatus.OK);
        for (String plaintext : new String[]{
                "192.0.2.3", "192.0.2.7", "192.0.2.9",
                "00:00:5e:00:53:01", "00:00:5e:00:53:02", "00:00:5e:00:53:03"}) {
            assertThat(queried.getBody()).doesNotContain(plaintext);
        }
        assertThat(queried.getBody()).contains("192.0.x.x", "00:00:5e:xx:xx:xx");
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
        headers.set("Idempotency-Key", requestId);
        return headers;
    }
}
