package com.tcgp.controlplane.bff;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.catchThrowableOfType;
import static org.springframework.test.web.client.match.MockRestRequestMatchers.header;
import static org.springframework.test.web.client.match.MockRestRequestMatchers.method;
import static org.springframework.test.web.client.match.MockRestRequestMatchers.requestTo;
import static org.springframework.test.web.client.response.MockRestResponseCreators.withStatus;
import static org.springframework.test.web.client.response.MockRestResponseCreators.withSuccess;

import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.test.web.client.MockRestServiceServer;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestTemplate;

class DataPlaneClientTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");

    private MockRestServiceServer server;
    private DataPlaneClient client;

    @BeforeEach
    void setUp() {
        RestTemplate restTemplate = new RestTemplate();
        server = MockRestServiceServer.bindTo(restTemplate).build();
        client = new DataPlaneClient(
                RestClient.builder(restTemplate).baseUrl("http://data-plane").build());
    }

    @Test
    void forwardsTenantRegionRoleHeadersAndQueryParameters() {
        server.expect(requestTo(
                        "http://data-plane/api/v1/compliance-results"
                                + "?page=2&pageSize=10&verdict=FAIL&riskLevel=HIGH"))
                .andExpect(method(HttpMethod.GET))
                .andExpect(header("X-Tenant-Id", TENANT_ID.toString()))
                .andExpect(header("X-Region-Id", REGION_ID.toString()))
                .andExpect(header("X-Roles", "AUDITOR,VIEWER"))
                .andExpect(header("X-User-Id", "alice"))
                .andRespond(withSuccess(
                        """
                        {"items":[{"resultId":"r1","tenantId":"t","regionId":"r",
                        "deviceIdHash":"abc","verdict":"FAIL","riskLevel":"HIGH",
                        "ruleId":"R-1","ruleVersion":"v1","matchedEvidence":[],
                        "evaluatedAt":"2026-12-21T00:00:00Z"}],
                        "page":2,"pageSize":10,"total":24}
                        """,
                        MediaType.APPLICATION_JSON));

        DataPlaneClient.DataPlanePage<DataPlaneClient.ComplianceResult> page =
                client.listComplianceResults(
                        context(), TENANT_ID, REGION_ID, 2, 10, "FAIL", "HIGH");

        server.verify();
        assertThat(page.total()).isEqualTo(24);
        assertThat(page.items()).singleElement()
                .extracting(DataPlaneClient.ComplianceResult::resultId)
                .isEqualTo("r1");
    }

    @Test
    void mapsUpstreamFailureToBadGateway() {
        server.expect(requestTo(
                        "http://data-plane/api/v1/actions?page=1&pageSize=20"))
                .andRespond(withStatus(HttpStatus.INTERNAL_SERVER_ERROR));

        BffUpstreamException error = catchThrowableOfType(
                () -> client.listActions(context(), TENANT_ID, REGION_ID, 1, 20, null),
                BffUpstreamException.class);

        assertThat(error).isNotNull();
        assertThat(error.status()).isEqualTo(HttpStatus.BAD_GATEWAY);
        assertThat(error.code()).isEqualTo("BFF_502");
    }

    private static TenantContext context() {
        return new TenantContext(
                TENANT_ID,
                REGION_ID,
                "alice",
                Set.of(Role.VIEWER, Role.AUDITOR),
                "req-1",
                "JUnit");
    }
}
