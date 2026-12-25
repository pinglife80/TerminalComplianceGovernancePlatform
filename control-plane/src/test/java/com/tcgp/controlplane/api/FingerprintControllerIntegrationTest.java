package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.argThat;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.BffUpstreamException;
import com.tcgp.controlplane.bff.DataPlaneClient;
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
class FingerprintControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final String FINGERPRINT_ID = "fp-0123456789abcdef";
    private static final String REVIEW_ID = "44444444-4444-4444-8444-444444444444";
    private static final String DEVICE_ID = "55555555-5555-4555-8555-555555555555";
    private static final String DEVICE_HASH = "a".repeat(64);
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
    void fingerprintRuleUpsertReviewResolveAccuracyAndAudit() {
        Map<String, Object> rule = Map.ofEntries(
                Map.entry("fingerprintId", FINGERPRINT_ID),
                Map.entry("tenantId", TENANT_ID.toString()),
                Map.entry("regionId", REGION_ID.toString()),
                Map.entry("name", "Chrome 桌面"),
                Map.entry("signalType", "UA"),
                Map.entry("matchType", "CONTAINS"),
                Map.entry("pattern", "Chrome/"),
                Map.entry("deviceType", "DESKTOP"),
                Map.entry("confidence", 0.7),
                Map.entry("priority", 80),
                Map.entry("enabled", true),
                Map.entry("version", 1),
                Map.entry("createdBy", "test-operator"),
                Map.entry("createdAt", "2026-12-24T12:00:00Z"),
                Map.entry("updatedBy", "test-operator"),
                Map.entry("updatedAt", "2026-12-24T12:00:00Z"));
        when(dataPlaneClient.listFingerprints(any(), eq(TENANT_ID), eq(REGION_ID)))
                .thenReturn(Map.of("items", List.of(rule)));

        ResponseEntity<String> listed = restTemplate.exchange(
                "/api/v1/fingerprints", HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")), String.class);
        assertThat(listed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(listed.getBody()).contains(FINGERPRINT_ID).contains("DESKTOP");

        Map<String, Object> createBody = Map.of(
                "name", "Chrome 桌面",
                "signalType", "ua",
                "matchType", "contains",
                "pattern", "Chrome/",
                "deviceType", "DESKTOP",
                "confidence", 0.7,
                "priority", 80);
        ResponseEntity<String> viewerCreate = restTemplate.exchange(
                "/api/v1/fingerprints", HttpMethod.POST,
                new HttpEntity<>(createBody, headers("VIEWER")), String.class);
        assertThat(viewerCreate.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(viewerCreate.getBody()).contains("AUTHZ_403");

        when(dataPlaneClient.upsertFingerprint(
                        any(), eq(TENANT_ID), eq(REGION_ID),
                        argThat(body -> "UA".equals(body.get("signalType"))
                                && "CONTAINS".equals(body.get("matchType"))
                                && "Chrome/".equals(body.get("pattern"))
                                && "DESKTOP".equals(body.get("deviceType"))
                                && Double.valueOf(0.7).equals(body.get("confidence"))
                                && Integer.valueOf(80).equals(body.get("priority")))))
                .thenReturn(rule);
        ResponseEntity<String> created = restTemplate.exchange(
                "/api/v1/fingerprints", HttpMethod.POST,
                new HttpEntity<>(createBody, headers("OPERATOR")), String.class);
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(created.getBody()).contains(FINGERPRINT_ID).contains("\"signalType\":\"UA\"");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("fingerprint.upsert");
            assertThat(event.resource()).isEqualTo("fingerprint:" + FINGERPRINT_ID);
            assertThat(event.afterState()).contains("fingerprintId=" + FINGERPRINT_ID)
                    .contains("signalType=UA")
                    .contains("pattern=Chrome/")
                    .contains("deviceType=DESKTOP")
                    .contains("confidence=0.7")
                    .contains("version=1");
        });

        for (Map<String, Object> invalid : List.of(
                Map.<String, Object>of(
                        "name", "x", "signalType", "UA", "matchType", "EXACT",
                        "pattern", "x", "deviceType", "X"),
                Map.<String, Object>of(
                        "name", "x", "signalType", "BAD", "matchType", "EXACT",
                        "pattern", "x", "deviceType", "X", "confidence", 0.5),
                Map.<String, Object>of(
                        "name", "x", "signalType", "UA", "matchType", "EXACT",
                        "pattern", "x", "deviceType", "X", "confidence", 0.5,
                        "fingerprintId", "bad-id"),
                Map.<String, Object>of(
                        "name", "x", "signalType", "UA", "matchType", "EXACT",
                        "pattern", "p".repeat(257), "deviceType", "X", "confidence", 0.5))) {
            ResponseEntity<String> rejected = restTemplate.exchange(
                    "/api/v1/fingerprints", HttpMethod.POST,
                    new HttpEntity<>(invalid, headers("OPERATOR")), String.class);
            assertThat(rejected.getStatusCode().value()).isEqualTo(422);
        }

        when(dataPlaneClient.getFingerprintAccuracy(any(), eq(TENANT_ID), eq(REGION_ID)))
                .thenReturn(Map.of(
                        "ruleCount", 1,
                        "enabledRuleCount", 1,
                        "reviewedCount", 1,
                        "confirmedCount", 1,
                        "correctedCount", 0,
                        "dismissedCount", 0,
                        "openReviewCount", 0,
                        "accuracy", 1.0,
                        "byDeviceType", List.of(Map.of(
                                "deviceType", "DESKTOP", "total", 1, "confirmed", 1,
                                "corrected", 0, "dismissed", 0, "open", 0, "accuracy", 1.0))));
        ResponseEntity<String> accuracy = restTemplate.exchange(
                "/api/v1/fingerprints/accuracy", HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")), String.class);
        assertThat(accuracy.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(accuracy.getBody()).contains("\"ruleCount\":1").contains("\"accuracy\":1.0");

        Map<String, Object> review = Map.of(
                "reviewId", REVIEW_ID,
                "tenantId", TENANT_ID.toString(),
                "regionId", REGION_ID.toString(),
                "deviceId", DEVICE_ID,
                "deviceIdHash", DEVICE_HASH,
                "observedType", "DESKTOP",
                "observedConfidence", 0.55,
                "status", "OPEN",
                "createdAt", "2026-12-24T12:00:00Z");
        when(dataPlaneClient.listFingerprintReviews(any(), eq(TENANT_ID), eq(REGION_ID), eq("OPEN")))
                .thenReturn(Map.of("items", List.of(review)));
        ResponseEntity<String> reviews = restTemplate.exchange(
                "/api/v1/fingerprint-reviews?status=open", HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")), String.class);
        assertThat(reviews.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(reviews.getBody()).contains(REVIEW_ID).contains(DEVICE_ID);
        ResponseEntity<String> badStatus = restTemplate.exchange(
                "/api/v1/fingerprint-reviews?status=BAD", HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")), String.class);
        assertThat(badStatus.getStatusCode().value()).isEqualTo(422);

        Map<String, Object> resolvedReview = Map.ofEntries(
                Map.entry("reviewId", REVIEW_ID),
                Map.entry("deviceId", DEVICE_ID),
                Map.entry("deviceIdHash", DEVICE_HASH),
                Map.entry("observedType", "DESKTOP"),
                Map.entry("observedConfidence", 0.55),
                Map.entry("status", "CORRECTED"),
                Map.entry("reviewedType", "LAPTOP"),
                Map.entry("reviewedBy", "test-operator"),
                Map.entry("reviewNote", "实为笔记本"),
                Map.entry("reviewedAt", "2026-12-24T12:05:00Z"),
                Map.entry("createdAt", "2026-12-24T12:00:00Z"));
        when(dataPlaneClient.resolveFingerprintReview(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq(REVIEW_ID),
                        argThat(body -> "CORRECTED".equals(body.get("decision"))
                                && "LAPTOP".equals(body.get("deviceType"))
                                && "实为笔记本".equals(body.get("note")))))
                .thenReturn(resolvedReview);

        Map<String, Object> resolveBody = Map.of(
                "decision", "CORRECTED", "deviceType", "LAPTOP", "note", "实为笔记本");
        ResponseEntity<String> viewerResolve = restTemplate.exchange(
                "/api/v1/fingerprint-reviews/" + REVIEW_ID + "/resolve", HttpMethod.POST,
                new HttpEntity<>(resolveBody, headers("VIEWER")), String.class);
        assertThat(viewerResolve.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        ResponseEntity<String> resolved = restTemplate.exchange(
                "/api/v1/fingerprint-reviews/" + REVIEW_ID + "/resolve", HttpMethod.POST,
                new HttpEntity<>(resolveBody, headers("OPERATOR")), String.class);
        assertThat(resolved.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(resolved.getBody()).contains("\"status\":\"CORRECTED\"")
                .contains("\"reviewedType\":\"LAPTOP\"");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("fingerprint.review.resolve");
            assertThat(event.resource()).isEqualTo("fingerprint-review:" + REVIEW_ID);
            assertThat(event.afterState()).contains("decision=CORRECTED")
                    .contains("observedType=DESKTOP")
                    .contains("reviewedType=LAPTOP")
                    .contains("deviceId=" + DEVICE_ID)
                    .contains("note=实为笔记本");
        });

        ResponseEntity<String> badReviewId = restTemplate.exchange(
                "/api/v1/fingerprint-reviews/not-a-uuid/resolve", HttpMethod.POST,
                new HttpEntity<>(resolveBody, headers("OPERATOR")), String.class);
        assertThat(badReviewId.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<String> missingCorrectedType = restTemplate.exchange(
                "/api/v1/fingerprint-reviews/" + REVIEW_ID + "/resolve", HttpMethod.POST,
                new HttpEntity<>(Map.of("decision", "CORRECTED"), headers("OPERATOR")), String.class);
        assertThat(missingCorrectedType.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<String> badDecision = restTemplate.exchange(
                "/api/v1/fingerprint-reviews/" + REVIEW_ID + "/resolve", HttpMethod.POST,
                new HttpEntity<>(Map.of("decision", "APPROVED"), headers("OPERATOR")), String.class);
        assertThat(badDecision.getStatusCode().value()).isEqualTo(422);

        when(dataPlaneClient.resolveFingerprintReview(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq(REVIEW_ID), any()))
                .thenThrow(new BffUpstreamException(HttpStatus.CONFLICT, "CONFLICT_409", "复核已处理"));
        ResponseEntity<String> conflict = restTemplate.exchange(
                "/api/v1/fingerprint-reviews/" + REVIEW_ID + "/resolve", HttpMethod.POST,
                new HttpEntity<>(resolveBody, headers("OPERATOR")), String.class);
        assertThat(conflict.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(conflict.getBody()).contains("CONFLICT_409");
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", REGION_ID.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("Idempotency-Key", "fingerprint-" + SEQ.incrementAndGet());
        return headers;
    }
}
