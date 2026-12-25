package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.AuditEvent;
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
class ListControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final AtomicInteger IDEMPOTENCY_SEQ = new AtomicInteger();

    @Autowired
    private TestRestTemplate restTemplate;

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    @MockitoSpyBean(name = "auditChainSink")
    private InMemoryAuditSink auditSink;

    @BeforeEach
    void setUp() {
        auditSink.clear();
        when(dataPlaneClient.listLists(any(), any(), any(), eq(1), eq(20), eq("ACTIVE"), eq("block")))
                .thenReturn(Map.of(
                        "items", List.of(listResponse()),
                        "page", 1,
                        "pageSize", 20,
                        "total", 1));
        when(dataPlaneClient.createList(any(), any(), any(), any()))
                .thenReturn(listResponse());
        when(dataPlaneClient.importListEntries(any(), any(), any(), eq("lst-1"), any()))
                .thenReturn(Map.ofEntries(
                        Map.entry("reportId", "imp-1"),
                        Map.entry("tenantId", TENANT_ID.toString()),
                        Map.entry("regionId", REGION_ID.toString()),
                        Map.entry("listId", "lst-1"),
                        Map.entry("format", "CSV"),
                        Map.entry("mode", "CREATE"),
                        Map.entry("total", 2),
                        Map.entry("created", 1),
                        Map.entry("updated", 0),
                        Map.entry("skipped", 0),
                        Map.entry("failed", 1),
                        Map.entry(
                                "errors",
                                List.of(Map.of("row", 2, "field", "value", "reason", "非法正则表达式"))),
                        Map.entry("importedBy", "test-operator"),
                        Map.entry("importedAt", "2026-12-24T00:00:00Z"),
                        Map.entry("listVersion", 2)));
        when(dataPlaneClient.unblockListEntry(any(), any(), any(), eq("lst-1"), any()))
                .thenReturn(Map.of(
                        "listId", "lst-1",
                        "entryId", "ent-1",
                        "updated", 1,
                        "state", "DISABLED",
                        "reason", "误报解封",
                        "version", 3));
        when(dataPlaneClient.revokeListEntries(any(), any(), any(), eq("lst-1"), any()))
                .thenReturn(Map.of(
                        "listId", "lst-1",
                        "mode", "IDS",
                        "requested", 2,
                        "revoked", 2,
                        "version", 4,
                        "reason", "应急批量撤销",
                        "revokedAt", "2026-12-24T00:00:00Z"));
        when(dataPlaneClient.rotateListDek(any(), any(), any(), eq("lst-1")))
                .thenReturn(Map.of(
                        "listId", "lst-1",
                        "dekVersion", 2,
                        "listVersion", 4,
                        "regions", List.of(REGION_ID.toString()),
                        "rotatedAt", "2026-12-24T00:00:00Z"));
        when(dataPlaneClient.reclaimLists(any(), any(), any()))
                .thenReturn(Map.of(
                        "expiredEntries", 2,
                        "expiredLists", 1,
                        "listIds", List.of("lst-expired"),
                        "executedAt", "2026-12-24T00:00:00Z"));
        when(dataPlaneClient.exportListEntries(any(), any(), any(), eq("lst-1"), eq("ACTIVE")))
                .thenReturn("entryId,listId,valueMasked,valueHmac\nent-1,lst-1,***,"
                        + "a".repeat(64) + "\n");
    }

    @Test
    void listExportReturnsMaskedCsvAndWritesAudit() {
        ResponseEntity<String> exported = restTemplate.exchange(
                "/api/v1/lists/lst-1/export?state=active",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(exported.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(exported.getHeaders().getContentType().toString()).startsWith("text/csv");
        assertThat(exported.getHeaders().getFirst(HttpHeaders.CONTENT_DISPOSITION))
                .contains("attachment");
        assertThat(exported.getHeaders().getCacheControl()).contains("no-store");
        assertThat(exported.getBody())
                .contains("entryId,listId,valueMasked,valueHmac")
                .contains("ent-1,lst-1,***,");
        verify(dataPlaneClient).exportListEntries(
                any(), eq(TENANT_ID), eq(REGION_ID), eq("lst-1"), eq("ACTIVE"));
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("list.export");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.resource()).isEqualTo("list:lst-1");
            assertThat(event.afterState()).contains("state=ACTIVE").contains("bytes=");
        });
    }

    @Test
    void listReadForwardsFiltersAndEntriesAreMasked() {
        ResponseEntity<String> lists = restTemplate.exchange(
                "/api/v1/lists?page=1&pageSize=20&state=active&name=block",
                HttpMethod.GET,
                new HttpEntity<>(headers("OPERATOR")),
                String.class);
        assertThat(lists.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(lists.getBody())
                .contains("\"total\":1")
                .contains("\"listId\":\"lst-1\"")
                .doesNotContain("valuePlaintext");

        verify(dataPlaneClient).listLists(
                any(), eq(TENANT_ID), eq(REGION_ID), eq(1), eq(20), eq("ACTIVE"), eq("block"));
        assertThat(auditSink.events()).isEmpty();
    }

    @Test
    void operatorCanCreateImportUnblockRotateAndReclaimWithAudit() {
        ResponseEntity<String> created = postJson("/api/v1/lists",
                "{\"name\":\"block-list\",\"matchType\":\"EXACT\",\"targetRegions\":[\"" + REGION_ID + "\"]}",
                "OPERATOR");
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        assertThat(created.getBody()).contains("\"listId\":\"lst-1\"");
        verify(dataPlaneClient).createList(any(), eq(TENANT_ID), eq(REGION_ID), any());

        ResponseEntity<String> imported = postJson(
                "/api/v1/lists/lst-1/entries:import",
                "{\"format\":\"CSV\",\"mode\":\"CREATE\",\"content\":\"value\\n203.0.113.9\\n\"}",
                "OPERATOR");
        assertThat(imported.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(imported.getBody()).contains("\"failed\":1").contains("\"row\":2");

        ResponseEntity<String> unblocked = postJson(
                "/api/v1/lists/lst-1/entries:unblock",
                "{\"entryId\":\"ent-1\",\"reason\":\"误报解封\"}",
                "OPERATOR");
        assertThat(unblocked.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(unblocked.getBody()).contains("\"state\":\"DISABLED\"");

        ResponseEntity<String> revoked = postJson(
                "/api/v1/lists/lst-1/entries:revoke",
                "{\"entryIds\":[\"ent-1\",\"ent-2\"],\"reason\":\"应急批量撤销\"}",
                "OPERATOR");
        assertThat(revoked.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(revoked.getBody())
                .contains("\"mode\":\"IDS\"")
                .contains("\"requested\":2")
                .contains("\"revoked\":2");
        verify(dataPlaneClient).revokeListEntries(
                any(), eq(TENANT_ID), eq(REGION_ID), eq("lst-1"), any());

        HttpHeaders rotateHeaders = headers("ADMIN");
        ResponseEntity<String> rotated = restTemplate.exchange(
                "/api/v1/lists/lst-1/dek:rotate",
                HttpMethod.POST,
                new HttpEntity<>(rotateHeaders),
                String.class);
        assertThat(rotated.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(rotated.getBody()).contains("\"dekVersion\":2");

        HttpHeaders reclaimHeaders = headers("ADMIN");
        ResponseEntity<String> reclaimed = restTemplate.exchange(
                "/api/v1/lists:reclaim",
                HttpMethod.POST,
                new HttpEntity<>(reclaimHeaders),
                String.class);
        assertThat(reclaimed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(reclaimed.getBody()).contains("\"expiredEntries\":2");

        assertThat(auditSink.events()).extracting(AuditEvent::action).containsExactly(
                "list.create",
                "list.entries.import",
                "list.entry.unblock",
                "list.entries.revoke",
                "list.dek.rotate",
                "lists.reclaim");
        assertThat(auditSink.events()).allSatisfy(event -> {
            assertThat(event.decision()).isEqualTo("ALLOW");
            // 审计不得记录导入明文或条目明文。
            assertThat(event.afterState()).doesNotContain("203.0.113.9").doesNotContain("误报解封");
        });
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("list.entries.revoke");
            assertThat(event.resource()).isEqualTo("list:lst-1");
            assertThat(event.afterState())
                    .contains("mode=IDS")
                    .contains("requested=2")
                    .contains("revoked=2");
        });
    }

    @Test
    void viewerCannotWriteListsAndForbiddenIsAudited() {
        ResponseEntity<ApiError> response = restTemplate.exchange(
                "/api/v1/lists",
                HttpMethod.POST,
                new HttpEntity<>("{\"name\":\"block-list\",\"matchType\":\"EXACT\"}",
                        jsonHeaders("VIEWER")),
                ApiError.class);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("AUTHZ_403");
        verify(dataPlaneClient, never()).createList(any(), any(), any(), any());
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("access");
            assertThat(event.decision()).isEqualTo("DENY");
        });
    }

    @Test
    void invalidListIdAndMissingIdempotencyKeyAreRejected() {
        HttpHeaders invalid = headers("OPERATOR");
        ResponseEntity<ApiError> invalidId = restTemplate.exchange(
                "/api/v1/lists/" + "a".repeat(129),
                HttpMethod.GET,
                new HttpEntity<>(invalid),
                ApiError.class);
        assertThat(invalidId.getStatusCode().value()).isEqualTo(422);
        assertThat(invalidId.getBody()).isNotNull();
        assertThat(invalidId.getBody().code()).isEqualTo("VAL_422");

        HttpHeaders noKey = headersWithoutIdempotency("OPERATOR");
        noKey.setContentType(MediaType.APPLICATION_JSON);
        ResponseEntity<ApiError> missingKey = restTemplate.exchange(
                "/api/v1/lists",
                HttpMethod.POST,
                new HttpEntity<>("{\"name\":\"block-list\",\"matchType\":\"EXACT\"}", noKey),
                ApiError.class);
        assertThat(missingKey.getStatusCode().value()).isEqualTo(422);
        verify(dataPlaneClient, never()).createList(any(), any(), any(), any());
    }

    private ResponseEntity<String> postJson(String path, String body, String roles) {
        return restTemplate.exchange(
                path,
                HttpMethod.POST,
                new HttpEntity<>(body, jsonHeaders(roles)),
                String.class);
    }

    private static Map<String, Object> listResponse() {
        return Map.ofEntries(
                Map.entry("listId", "lst-1"),
                Map.entry("tenantId", TENANT_ID.toString()),
                Map.entry("regionId", REGION_ID.toString()),
                Map.entry("name", "block-list"),
                Map.entry("matchType", "EXACT"),
                Map.entry("targetRegions", List.of(REGION_ID.toString())),
                Map.entry("state", "ACTIVE"),
                Map.entry("source", "MANUAL"),
                Map.entry("description", "测试名单"),
                Map.entry("effectiveFrom", ""),
                Map.entry("effectiveUntil", ""),
                Map.entry("expireAt", ""),
                Map.entry("version", 1),
                Map.entry("currentDekVersion", 1),
                Map.entry("createdBy", "admin"),
                Map.entry("updatedBy", "admin"),
                Map.entry("createdAt", "2026-12-24T00:00:00Z"),
                Map.entry("updatedAt", "2026-12-24T00:00:00Z"));
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", REGION_ID.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("X-Request-Id", "req-lists");
        headers.set("Idempotency-Key", "lists-test-" + IDEMPOTENCY_SEQ.incrementAndGet());
        return headers;
    }

    private static HttpHeaders headersWithoutIdempotency(String roles) {
        HttpHeaders headers = headers(roles);
        headers.remove("Idempotency-Key");
        return headers;
    }

    private static HttpHeaders jsonHeaders(String roles) {
        HttpHeaders headers = headers(roles);
        headers.setContentType(MediaType.APPLICATION_JSON);
        return headers;
    }
}
