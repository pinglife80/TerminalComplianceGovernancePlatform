package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.security.TenantContextFilter;
import java.util.UUID;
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

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class MetricsControllerIntegrationTest {

    private static final UUID TENANT = UUID.fromString("99999999-9999-4999-8999-999999999999");
    private static final UUID REGION = UUID.fromString("88888888-8888-4888-8888-888888888888");

    @Autowired
    private TestRestTemplate restTemplate;

    @Test
    void prometheusExposesBusinessGaugesWithScopeLabels() {
        HttpHeaders headers = headers("VIEWER");
        headers.setAccept(java.util.List.of(MediaType.TEXT_PLAIN));

        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/metrics:prometheus",
                HttpMethod.GET,
                new HttpEntity<>(headers),
                String.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getHeaders().getContentType())
                .isNotNull()
                .satisfies(type -> assertThat(type.toString()).contains("text/plain"));
        String labels = "tenant_id=\"" + TENANT + "\",region_id=\"" + REGION + "\"";
        assertThat(response.getBody())
                .contains("# TYPE tcgp_rules_total gauge")
                .contains("tcgp_rules_total{" + labels + "} ")
                .contains("# TYPE tcgp_reconciliation_diff gauge")
                .contains("tcgp_reconciliation_diff{" + labels + "} ");
    }

    @Test
    void prometheusRequiresRuleReadPermission() {
        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/metrics:prometheus",
                HttpMethod.GET,
                new HttpEntity<>(headers(null)),
                String.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.set(TenantContextFilter.HEADER_TENANT, TENANT.toString());
        headers.set(TenantContextFilter.HEADER_REGION, REGION.toString());
        if (roles != null) {
            headers.set(TenantContextFilter.HEADER_ROLES, roles);
        }
        return headers;
    }
}
