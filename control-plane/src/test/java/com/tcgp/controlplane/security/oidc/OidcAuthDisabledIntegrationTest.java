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
import org.springframework.http.ResponseEntity;

/** OIDC 默认关闭时认证端点 fail-closed 返回 503，不影响既有测试桩模式。 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class OidcAuthDisabledIntegrationTest {

    private static final UUID TENANT = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION = UUID.fromString("22222222-2222-4222-8222-222222222222");

    @Autowired
    private TestRestTemplate restTemplate;

    @Test
    void loginAndCallbackReturnServiceUnavailableWhenOidcDisabled() {
        ResponseEntity<ApiError> login = restTemplate.exchange(
                "/api/v1/auth/login", HttpMethod.GET, HttpEntity.EMPTY, ApiError.class);
        assertThat(login.getStatusCode().value()).isEqualTo(503);
        assertThat(login.getBody()).isNotNull();
        assertThat(login.getBody().code()).isEqualTo("DEP_503");
        assertThat(login.getBody().message()).contains("OIDC");

        ResponseEntity<ApiError> callback = restTemplate.exchange(
                "/api/v1/auth/callback?code=x&state=y",
                HttpMethod.GET,
                HttpEntity.EMPTY,
                ApiError.class);
        assertThat(callback.getStatusCode().value()).isEqualTo(503);
        assertThat(callback.getBody()).isNotNull();
        assertThat(callback.getBody().code()).isEqualTo("DEP_503");
    }

    @Test
    void sessionAndMutationsReturnServiceUnavailableWithTrustedContext() {
        HttpHeaders headers = new HttpHeaders();
        headers.set("X-Tenant-Id", TENANT.toString());
        headers.set("X-Region-Id", REGION.toString());
        headers.set("X-Roles", "ADMIN");
        headers.set("X-User-Id", "dev-admin");
        ResponseEntity<ApiError> session = restTemplate.exchange(
                "/api/v1/auth/session",
                HttpMethod.GET,
                new HttpEntity<>(headers),
                ApiError.class);
        assertThat(session.getStatusCode().value()).isEqualTo(503);
        assertThat(session.getBody()).isNotNull();
        assertThat(session.getBody().code()).isEqualTo("DEP_503");

        headers.set("Idempotency-Key", "logout-disabled-1");
        ResponseEntity<ApiError> logout = restTemplate.exchange(
                "/api/v1/auth/logout",
                HttpMethod.POST,
                new HttpEntity<>(headers),
                ApiError.class);
        assertThat(logout.getStatusCode().value()).isEqualTo(503);
        assertThat(logout.getBody()).isNotNull();
        assertThat(logout.getBody().code()).isEqualTo("DEP_503");
    }
}
