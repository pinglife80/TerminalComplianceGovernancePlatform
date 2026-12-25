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
class IPPoolControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final String POOL_ID = "pool-0123456789abcdef";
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
    void ipPoolListCreatePermissionsValidationAndAudit() {
        Map<String, Object> pool = Map.ofEntries(
                Map.entry("poolId", POOL_ID),
                Map.entry("tenantId", TENANT_ID.toString()),
                Map.entry("regionId", REGION_ID.toString()),
                Map.entry("name", "办公网段"),
                Map.entry("cidr", "192.0.2.0/24"),
                Map.entry("vlan", "20"),
                Map.entry("description", "办公终端地址池"),
                Map.entry("totalAddresses", 254),
                Map.entry("usedAddresses", 2),
                Map.entry("utilization", 0.0079),
                Map.entry("createdBy", "test-operator"),
                Map.entry("createdAt", "2026-12-24T12:00:00Z"),
                Map.entry("updatedBy", "test-operator"),
                Map.entry("updatedAt", "2026-12-24T12:00:00Z"));
        when(dataPlaneClient.listIPPools(any(), eq(TENANT_ID), eq(REGION_ID)))
                .thenReturn(Map.of("items", List.of(pool)));

        ResponseEntity<String> listed = restTemplate.exchange(
                "/api/v1/ip-pools", HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")), String.class);
        assertThat(listed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(listed.getBody()).contains(POOL_ID).contains("192.0.2.0/24")
                .contains("\"totalAddresses\":254");

        Map<String, Object> createBody = Map.of(
                "name", "办公网段",
                "cidr", "192.0.2.0/24",
                "vlan", "20",
                "description", "办公终端地址池");
        ResponseEntity<String> viewerCreate = restTemplate.exchange(
                "/api/v1/ip-pools", HttpMethod.POST,
                new HttpEntity<>(createBody, headers("VIEWER")), String.class);
        assertThat(viewerCreate.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(viewerCreate.getBody()).contains("AUTHZ_403");

        when(dataPlaneClient.createIPPool(
                        any(), eq(TENANT_ID), eq(REGION_ID),
                        argThat(body -> "办公网段".equals(body.get("name"))
                                && "192.0.2.0/24".equals(body.get("cidr"))
                                && "20".equals(body.get("vlan"))
                                && "办公终端地址池".equals(body.get("description")))))
                .thenReturn(pool);
        ResponseEntity<String> created = restTemplate.exchange(
                "/api/v1/ip-pools", HttpMethod.POST,
                new HttpEntity<>(createBody, headers("OPERATOR")), String.class);
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        assertThat(created.getBody()).contains(POOL_ID).contains("\"utilization\":0.0079");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("ip_pool.create");
            assertThat(event.resource()).isEqualTo("ip-pool:" + POOL_ID);
            // 审计链对 IP/CIDR 自动脱敏，仅保留网段前缀与结构信息。
            assertThat(event.afterState()).contains("poolId=" + POOL_ID)
                    .contains("cidr=192.0.")
                    .contains("vlan=20")
                    .contains("totalAddresses=254")
                    .contains("usedAddresses=2")
                    .contains("description=办公终端地址池");
        });

        for (Map<String, Object> invalid : List.of(
                Map.<String, Object>of("name", "x", "cidr", "not-a-cidr"),
                Map.<String, Object>of("name", "x", "cidr", "192.0.2.0/7"),
                Map.<String, Object>of("name", "x", "cidr", "300.0.2.0/24"),
                Map.<String, Object>of("name", "x", "cidr", "192.0.2.0/24", "vlan", "0"),
                Map.<String, Object>of("name", "x", "cidr", "192.0.2.0/24", "vlan", "4095"),
                Map.<String, Object>of("name", "x", "cidr", "192.0.2.0/24", "vlan", "abc"),
                Map.<String, Object>of("name", "", "cidr", "192.0.2.0/24"),
                Map.<String, Object>of("name", "x", "cidr", "192.0.2.0/24",
                        "description", "d".repeat(257)))) {
            ResponseEntity<String> rejected = restTemplate.exchange(
                    "/api/v1/ip-pools", HttpMethod.POST,
                    new HttpEntity<>(invalid, headers("OPERATOR")), String.class);
            assertThat(rejected.getStatusCode().value()).isEqualTo(422);
        }

        when(dataPlaneClient.createIPPool(any(), eq(TENANT_ID), eq(REGION_ID), any()))
                .thenThrow(new BffUpstreamException(HttpStatus.CONFLICT, "CONFLICT_409", "下游状态冲突"));
        ResponseEntity<String> conflict = restTemplate.exchange(
                "/api/v1/ip-pools", HttpMethod.POST,
                new HttpEntity<>(createBody, headers("OPERATOR")), String.class);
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
        headers.set("Idempotency-Key", "ip-pool-" + SEQ.incrementAndGet());
        return headers;
    }
}
