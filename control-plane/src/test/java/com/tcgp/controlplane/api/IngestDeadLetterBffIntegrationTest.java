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
class IngestDeadLetterBffIntegrationTest {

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
    void deadLetterListGetReplayPermissionAndAudit() {
        Map<String, Object> item = Map.of(
                "eventId", "evt-1",
                "sourceId", "src-http-1",
                "sourceType", "SYSLOG",
                "protocol", "TLS",
                "reason", "decode_failed",
                "truncated", false,
                "failedAt", "2026-12-28T10:00:00Z",
                "replayState", "PENDING",
                "replayAttempts", 0);
        when(dataPlaneClient.listDeadLetters(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq(20), eq(5), eq("src-http-1"), eq("PENDING")))
                .thenReturn(Map.of("items", List.of(item), "count", 1));
        ResponseEntity<String> listed = restTemplate.exchange(
                "/api/v1/ingest/dead-letters?limit=20&offset=5&sourceId=src-http-1&replayState=PENDING",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(listed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(listed.getBody()).contains("evt-1").contains("\"count\":1");

        when(dataPlaneClient.getDeadLetter(any(), eq(TENANT_ID), eq(REGION_ID), eq("evt-1")))
                .thenReturn(item);
        ResponseEntity<String> detail = restTemplate.exchange(
                "/api/v1/ingest/dead-letters/evt-1",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(detail.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(detail.getBody()).contains("decode_failed");

        when(dataPlaneClient.replayDeadLetter(any(), eq(TENANT_ID), eq(REGION_ID), eq("evt-1")))
                .thenReturn(Map.of(
                        "eventId", "evt-1",
                        "outcome", "emitted",
                        "replayed", true,
                        "alreadyReplayed", false,
                        "attempts", 1));
        ResponseEntity<String> replayed = restTemplate.exchange(
                "/api/v1/ingest/dead-letters/evt-1:replay",
                HttpMethod.POST,
                new HttpEntity<>(headers("OPERATOR")),
                String.class);
        assertThat(replayed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(replayed.getBody()).contains("\"replayed\":true").contains("emitted");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("ingest.dead_letter.replay");
            assertThat(event.resource()).isEqualTo("dead-letter:evt-1");
            assertThat(event.afterState()).contains("outcome=emitted")
                    .contains("replayed=true")
                    .contains("attempts=1");
        });
        verify(dataPlaneClient).replayDeadLetter(
                any(), eq(TENANT_ID), eq(REGION_ID), eq("evt-1"));

        ResponseEntity<String> viewerReplay = restTemplate.exchange(
                "/api/v1/ingest/dead-letters/evt-1:replay",
                HttpMethod.POST,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(viewerReplay.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(viewerReplay.getBody()).contains("AUTHZ_403");

        ResponseEntity<String> badLimit = restTemplate.exchange(
                "/api/v1/ingest/dead-letters?limit=500",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(badLimit.getStatusCode().value()).isEqualTo(422);

        HttpHeaders noKey = headers("OPERATOR");
        noKey.remove("Idempotency-Key");
        ResponseEntity<String> missingKey = restTemplate.exchange(
                "/api/v1/ingest/dead-letters/evt-1:replay",
                HttpMethod.POST,
                new HttpEntity<>(noKey),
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
        headers.set("Idempotency-Key", "dead-letter-test-" + SEQ.incrementAndGet());
        return headers;
    }
}
