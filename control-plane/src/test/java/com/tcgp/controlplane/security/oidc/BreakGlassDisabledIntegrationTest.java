package com.tcgp.controlplane.security.oidc;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.api.ApiError;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.resttestclient.TestRestTemplate;
import org.springframework.boot.resttestclient.autoconfigure.AutoConfigureTestRestTemplate;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.http.HttpEntity;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpMethod;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;

/** break-glass 默认关闭时端点 fail-closed 返回 503，不影响既有测试桩模式。 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class BreakGlassDisabledIntegrationTest {

    private static final UUID TENANT = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION = UUID.fromString("22222222-2222-4222-8222-222222222222");

    @Autowired
    private TestRestTemplate restTemplate;

    @Test
    void loginAndManagementEndpointsReturnServiceUnavailableWhenDisabled() {
        HttpHeaders loginHeaders = new HttpHeaders();
        loginHeaders.setContentType(MediaType.APPLICATION_JSON);
        loginHeaders.set("Idempotency-Key", "break-glass-disabled-login");
        ResponseEntity<ApiError> login = restTemplate.exchange(
                "/api/v1/auth/break-glass/login",
                HttpMethod.POST,
                new HttpEntity<>("{\"accountId\":\"break-glass\",\"password\":\"x\"}", loginHeaders),
                ApiError.class);
        assertThat(login.getStatusCode().value()).isEqualTo(503);
        assertThat(login.getBody()).isNotNull();
        assertThat(login.getBody().code()).isEqualTo("DEP_503");
        assertThat(login.getBody().message()).contains("break-glass");

        HttpHeaders headers = new HttpHeaders();
        headers.set("X-Tenant-Id", TENANT.toString());
        headers.set("X-Region-Id", REGION.toString());
        headers.set("X-Roles", "ADMIN");
        headers.set("X-User-Id", "dev-admin");
        headers.set("Idempotency-Key", "break-glass-disabled-1");
        headers.setContentType(MediaType.APPLICATION_JSON);
        ResponseEntity<ApiError> request = restTemplate.exchange(
                "/api/v1/auth/break-glass/activations",
                HttpMethod.POST,
                new HttpEntity<>("{\"reason\":\"test\"}", headers),
                ApiError.class);
        assertThat(request.getStatusCode().value()).isEqualTo(503);
        assertThat(request.getBody()).isNotNull();
        assertThat(request.getBody().code()).isEqualTo("DEP_503");
    }
}
