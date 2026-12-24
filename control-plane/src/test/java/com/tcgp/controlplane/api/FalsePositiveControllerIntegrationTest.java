package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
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

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class FalsePositiveControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final AtomicInteger SEQ = new AtomicInteger();

    @Autowired
    private TestRestTemplate restTemplate;

    @Autowired
    private InMemoryAuditSink auditSink;

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    @BeforeEach
    void setUp() {
        auditSink.clear();
        Map<String, Object> review = new LinkedHashMap<>();
        review.put("reviewId", "fp-1");
        review.put("resultId", "res-1");
        review.put("ruleId", "R-USB-001");
        review.put("category", "LIST");
        review.put("listUnblockRequested", true);
        review.put("listUnblocked", true);
        review.put("listUnblockCount", 1);
        review.put("sampleId", "smp-1");
        review.put("improvementId", "imp-1");
        Map<String, Object> sample = new LinkedHashMap<>();
        sample.put("sampleId", "smp-1");
        sample.put("expectedVerdict", "PASS");
        Map<String, Object> improvement = new LinkedHashMap<>();
        improvement.put("improvementId", "imp-1");
        improvement.put("status", "OPEN");
        when(dataPlaneClient.markFalsePositive(any(), any(), any(), any())).thenReturn(Map.of(
                "alreadyMarked", false, "review", review, "sample", sample, "improvement", improvement));
        when(dataPlaneClient.listFalsePositives(any(), any(), any(), anyInt(), anyInt(), any(), any(), any()))
                .thenReturn(Map.of("items", List.of(review), "page", 1, "pageSize", 20, "total", 1));
        when(dataPlaneClient.listFalsePositiveSamples(any(), any(), any(), anyInt(), anyInt(), any(), any()))
                .thenReturn(Map.of("items", List.of(sample), "page", 1, "pageSize", 20, "total", 1));
        when(dataPlaneClient.listImprovementItems(any(), any(), any(), anyInt(), anyInt(), any(), any()))
                .thenReturn(Map.of("items", List.of(improvement), "page", 1, "pageSize", 20, "total", 1));
    }

    @Test
    void markFalsePositiveRequiresWritePermissionValidationAndAudits() {
        ResponseEntity<ApiError> denied = restTemplate.exchange(
                "/api/v1/false-positives",
                HttpMethod.POST,
                new HttpEntity<>(
                        Map.of("resultId", "res-1", "reason", "规则误命中"),
                        jsonHeaders("AUDITOR")),
                ApiError.class);
        assertThat(denied.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(denied.getBody()).isNotNull();
        assertThat(denied.getBody().code()).isEqualTo("AUTHZ_403");

        auditSink.clear();
        ResponseEntity<ApiError> invalid = restTemplate.exchange(
                "/api/v1/false-positives",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("resultId", "res-1", "reason", " "), jsonHeaders("OPERATOR")),
                ApiError.class);
        assertThat(invalid.getStatusCode().value()).isEqualTo(422);
        assertThat(invalid.getBody()).isNotNull();
        assertThat(invalid.getBody().code()).isEqualTo("VAL_422");

        ResponseEntity<ApiError> missingEntry = restTemplate.exchange(
                "/api/v1/false-positives",
                HttpMethod.POST,
                new HttpEntity<>(
                        Map.of("resultId", "res-1", "reason", "名单误命中", "listId", "lst-1"),
                        jsonHeaders("OPERATOR")),
                ApiError.class);
        assertThat(missingEntry.getStatusCode().value()).isEqualTo(422);

        auditSink.clear();
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("resultId", "res-1");
        body.put("reason", "名单误命中供应商设备");
        body.put("category", "LIST");
        body.put("listId", "lst-1");
        body.put("entryId", "ent-1");
        ResponseEntity<String> marked = restTemplate.exchange(
                "/api/v1/false-positives",
                HttpMethod.POST,
                new HttpEntity<>(body, jsonHeaders("OPERATOR")),
                String.class);
        assertThat(marked.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(marked.getBody()).contains("\"reviewId\":\"fp-1\"").contains("\"alreadyMarked\":false");
        @SuppressWarnings("unchecked")
        var captor = org.mockito.ArgumentCaptor.forClass(Map.class);
        verify(dataPlaneClient).markFalsePositive(any(), eq(TENANT_ID), eq(REGION_ID), captor.capture());
        assertThat(captor.getValue())
                .containsEntry("resultId", "res-1")
                .containsEntry("reason", "名单误命中供应商设备")
                .containsEntry("category", "LIST")
                .containsEntry("listId", "lst-1")
                .containsEntry("entryId", "ent-1");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("false_positive.marked");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.resource()).isEqualTo("compliance_result:res-1");
            assertThat(event.afterState())
                    .contains("reviewId=fp-1")
                    .contains("category=LIST")
                    .contains("listUnblockRequested=true")
                    .contains("listUnblocked=true")
                    .contains("sampleId=smp-1")
                    .contains("improvementId=imp-1")
                    .contains("alreadyMarked=false");
        });
    }

    @Test
    void reviewSampleAndImprovementQueriesForwardFilters() {
        ResponseEntity<String> reviews = restTemplate.exchange(
                "/api/v1/false-positives?page=2&pageSize=10&ruleId=R-USB-001&category=LIST",
                HttpMethod.GET,
                new HttpEntity<>(headers("AUDITOR")),
                String.class);
        assertThat(reviews.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(reviews.getBody()).contains("fp-1");
        verify(dataPlaneClient).listFalsePositives(
                any(), eq(TENANT_ID), eq(REGION_ID), eq(2), eq(10), eq(""), eq("R-USB-001"), eq("LIST"));

        ResponseEntity<String> samples = restTemplate.exchange(
                "/api/v1/false-positive-samples?resultId=res-1",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(samples.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(samples.getBody()).contains("smp-1");
        verify(dataPlaneClient).listFalsePositiveSamples(
                any(), eq(TENANT_ID), eq(REGION_ID), eq(1), eq(20), eq(""), eq("res-1"));

        ResponseEntity<String> improvements = restTemplate.exchange(
                "/api/v1/improvement-items?ruleId=R-USB-001&status=OPEN",
                HttpMethod.GET,
                new HttpEntity<>(headers("OPERATOR")),
                String.class);
        assertThat(improvements.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(improvements.getBody()).contains("imp-1");
        verify(dataPlaneClient).listImprovementItems(
                any(), eq(TENANT_ID), eq(REGION_ID), eq(1), eq(20), eq("R-USB-001"), eq("OPEN"));

        ResponseEntity<ApiError> badCategory = restTemplate.exchange(
                "/api/v1/false-positives?category=BAD",
                HttpMethod.GET,
                new HttpEntity<>(headers("AUDITOR")),
                ApiError.class);
        assertThat(badCategory.getStatusCode().value()).isEqualTo(422);

        ResponseEntity<ApiError> badStatus = restTemplate.exchange(
                "/api/v1/improvement-items?status=BAD",
                HttpMethod.GET,
                new HttpEntity<>(headers("AUDITOR")),
                ApiError.class);
        assertThat(badStatus.getStatusCode().value()).isEqualTo(422);
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", REGION_ID.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("X-Request-Id", "req-false-positive-" + SEQ.get());
        headers.set("Idempotency-Key", "false-positive-test-" + SEQ.incrementAndGet());
        return headers;
    }

    private static HttpHeaders jsonHeaders(String roles) {
        HttpHeaders headers = headers(roles);
        headers.setContentType(MediaType.APPLICATION_JSON);
        return headers;
    }
}
