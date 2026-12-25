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
class GovernanceControllerIntegrationTest {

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
    void tenantAndRegionGovernanceLifecyclePermissionsValidationAndAudit() throws Exception {
        UUID tenantId = UUID.randomUUID();
        UUID regionId = UUID.randomUUID();
        UUID otherRegionId = UUID.randomUUID();

        ResponseEntity<String> viewerList = restTemplate.exchange(
                "/api/v1/tenants",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", tenantId, regionId)),
                String.class);
        assertThat(viewerList.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode defaultPage = JSON.readTree(viewerList.getBody());
        assertThat(defaultPage.get("total").asLong()).isEqualTo(1);
        JsonNode synthTenant = defaultPage.get("items").get(0);
        assertThat(synthTenant.get("tenantId").asString()).isEqualTo(tenantId.toString());
        assertThat(synthTenant.get("version").asInt()).isZero();
        assertThat(synthTenant.get("regions").get(0).get("regionId").asString())
                .isEqualTo(regionId.toString());
        assertThat(synthTenant.get("regions").get(0).get("timezone").asString())
                .isEqualTo("UTC");

        Map<String, Object> createBody = new LinkedHashMap<>();
        createBody.put("name", "华东制造集团");
        createBody.put("regionName", "上海园区");
        createBody.put("timezone", "Asia/Shanghai");
        createBody.put("dataRetentionDays", 730);
        createBody.put("crossBorderPolicy", "REVIEW");

        ResponseEntity<String> viewerCreate = restTemplate.exchange(
                "/api/v1/tenants",
                HttpMethod.POST,
                new HttpEntity<>(createBody, headers("VIEWER", tenantId, regionId)),
                String.class);
        assertThat(viewerCreate.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(viewerCreate.getBody()).contains("AUTHZ_403");

        ResponseEntity<String> created = restTemplate.exchange(
                "/api/v1/tenants",
                HttpMethod.POST,
                new HttpEntity<>(createBody, headers("ADMIN", tenantId, regionId)),
                String.class);
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        JsonNode createdBody = JSON.readTree(created.getBody());
        assertThat(createdBody.get("name").asString()).isEqualTo("华东制造集团");
        assertThat(createdBody.get("status").asString()).isEqualTo("ACTIVE");
        assertThat(createdBody.get("version").asInt()).isEqualTo(1);
        JsonNode createdRegion = createdBody.get("regions").get(0);
        assertThat(createdRegion.get("regionId").asString()).isEqualTo(regionId.toString());
        assertThat(createdRegion.get("name").asString()).isEqualTo("上海园区");
        assertThat(createdRegion.get("timezone").asString()).isEqualTo("Asia/Shanghai");
        assertThat(createdRegion.get("dataRetentionDays").asInt()).isEqualTo(730);
        assertThat(createdRegion.get("crossBorderPolicy").asString()).isEqualTo("REVIEW");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("tenant.create");
            assertThat(event.resource()).isEqualTo("tenant:" + tenantId);
            assertThat(event.afterState()).contains("name=华东制造集团")
                    .contains("timezone=Asia/Shanghai")
                    .contains("retentionDays=730")
                    .contains("crossBorderPolicy=REVIEW");
        });

        ResponseEntity<ApiError> duplicate = restTemplate.exchange(
                "/api/v1/tenants",
                HttpMethod.POST,
                new HttpEntity<>(createBody, headers("ADMIN", tenantId, regionId)),
                ApiError.class);
        assertThat(duplicate.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(duplicate.getBody().code()).isEqualTo("CONFLICT_409");

        ResponseEntity<String> badTimezone = restTemplate.exchange(
                "/api/v1/tenants",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("name", "测试租户", "timezone", "Mars/Olympus"),
                        headers("ADMIN", UUID.randomUUID(), UUID.randomUUID())),
                String.class);
        assertThat(badTimezone.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<String> badRetention = restTemplate.exchange(
                "/api/v1/tenants",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("name", "测试租户", "dataRetentionDays", 0),
                        headers("ADMIN", UUID.randomUUID(), UUID.randomUUID())),
                String.class);
        assertThat(badRetention.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<String> badPolicy = restTemplate.exchange(
                "/api/v1/tenants",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("name", "测试租户", "crossBorderPolicy", "UNKNOWN"),
                        headers("ADMIN", UUID.randomUUID(), UUID.randomUUID())),
                String.class);
        assertThat(badPolicy.getStatusCode().value()).isEqualTo(422);

        ResponseEntity<String> regionRead = restTemplate.exchange(
                "/api/v1/regions/" + regionId,
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", tenantId, regionId)),
                String.class);
        assertThat(regionRead.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(regionRead.getBody()).get("name").asString())
                .isEqualTo("上海园区");

        ResponseEntity<String> crossRegion = restTemplate.exchange(
                "/api/v1/regions/" + otherRegionId,
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", tenantId, regionId)),
                String.class);
        assertThat(crossRegion.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(crossRegion.getBody()).contains("AUTHZ_403");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.decision()).isEqualTo("DENY");
            assertThat(event.reason()).isEqualTo("DATA_SCOPE_MISMATCH");
        });

        Map<String, Object> patchBody = new LinkedHashMap<>();
        patchBody.put("timezone", "Asia/Tokyo");
        patchBody.put("dataRetentionDays", 1095);
        patchBody.put("crossBorderPolicy", "DENY");
        patchBody.put("status", "SUSPENDED");
        ResponseEntity<String> viewerPatch = restTemplate.exchange(
                "/api/v1/regions/" + regionId,
                HttpMethod.PATCH,
                new HttpEntity<>(patchBody, headers("VIEWER", tenantId, regionId)),
                String.class);
        assertThat(viewerPatch.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        ResponseEntity<String> updated = restTemplate.exchange(
                "/api/v1/regions/" + regionId,
                HttpMethod.PATCH,
                new HttpEntity<>(patchBody, headers("ADMIN", tenantId, regionId)),
                String.class);
        assertThat(updated.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode updatedBody = JSON.readTree(updated.getBody());
        assertThat(updatedBody.get("name").asString()).isEqualTo("上海园区");
        assertThat(updatedBody.get("timezone").asString()).isEqualTo("Asia/Tokyo");
        assertThat(updatedBody.get("dataRetentionDays").asInt()).isEqualTo(1095);
        assertThat(updatedBody.get("crossBorderPolicy").asString()).isEqualTo("DENY");
        assertThat(updatedBody.get("status").asString()).isEqualTo("SUSPENDED");
        assertThat(updatedBody.get("version").asInt()).isEqualTo(2);
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("region.update");
            assertThat(event.resource()).isEqualTo("region:" + regionId);
            assertThat(event.beforeState()).contains("timezone=Asia/Shanghai");
            assertThat(event.afterState()).contains("timezone=Asia/Tokyo")
                    .contains("status=SUSPENDED")
                    .contains("crossBorderPolicy=DENY");
        });

        ResponseEntity<String> crossRegionPatch = restTemplate.exchange(
                "/api/v1/regions/" + otherRegionId,
                HttpMethod.PATCH,
                new HttpEntity<>(patchBody, headers("ADMIN", tenantId, regionId)),
                String.class);
        assertThat(crossRegionPatch.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        ResponseEntity<String> emptyPatch = restTemplate.exchange(
                "/api/v1/regions/" + regionId,
                HttpMethod.PATCH,
                new HttpEntity<>(Map.of(), headers("ADMIN", tenantId, regionId)),
                String.class);
        assertThat(emptyPatch.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<String> badRegionTimezone = restTemplate.exchange(
                "/api/v1/regions/" + regionId,
                HttpMethod.PATCH,
                new HttpEntity<>(Map.of("timezone", "Not/AZone"),
                        headers("ADMIN", tenantId, regionId)),
                String.class);
        assertThat(badRegionTimezone.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<String> badRegionStatus = restTemplate.exchange(
                "/api/v1/regions/" + regionId,
                HttpMethod.PATCH,
                new HttpEntity<>(Map.of("status", "DELETED"),
                        headers("ADMIN", tenantId, regionId)),
                String.class);
        assertThat(badRegionStatus.getStatusCode().value()).isEqualTo(422);

        UUID freshTenant = UUID.randomUUID();
        UUID freshRegion = UUID.randomUUID();
        ResponseEntity<String> autoInit = restTemplate.exchange(
                "/api/v1/regions/" + freshRegion,
                HttpMethod.PATCH,
                new HttpEntity<>(Map.of("name", "自动初始化区域"),
                        headers("ADMIN", freshTenant, freshRegion)),
                String.class);
        assertThat(autoInit.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode autoInitBody = JSON.readTree(autoInit.getBody());
        assertThat(autoInitBody.get("name").asString()).isEqualTo("自动初始化区域");
        assertThat(autoInitBody.get("version").asInt()).isEqualTo(1);
    }

    private static HttpHeaders headers(String roles, UUID tenantId, UUID regionId) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set("X-Tenant-Id", tenantId.toString());
        headers.set("X-Region-Id", regionId.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("Idempotency-Key", "gov-test-" + SEQ.incrementAndGet());
        return headers;
    }
}
