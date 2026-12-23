package com.tcgp.controlplane.security.breakglass;

import static org.assertj.core.api.Assertions.assertThatCode;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.time.Duration;
import java.util.List;
import java.util.UUID;
import java.util.function.Consumer;
import org.junit.jupiter.api.Test;

/** break-glass 启动配置断言（ADR-0006、生产禁桩与短 TTL）。 */
class BreakGlassPropertiesTest {

    private static final UUID TENANT = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION = UUID.fromString("22222222-2222-4222-8222-222222222222");

    @Test
    void disabledConfigurationSkipsValidation() {
        BreakGlassProperties properties = new BreakGlassProperties();
        assertThatCode(() -> properties.validate(true, false)).doesNotThrowAnyException();
        assertThatCode(() -> properties.validate(false, false)).doesNotThrowAnyException();
    }

    @Test
    void enabledRequiresOidcAndRejectsTrustedHeaders() {
        BreakGlassProperties properties = valid();
        assertThatThrownBy(() -> properties.validate(true, true))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("测试身份请求头");
        assertThatThrownBy(() -> properties.validate(false, false))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("OIDC");
    }

    @Test
    void enabledRequiresAccountScopeCredentialAndSafeTtl() {
        assertInvalid(p -> p.setAccountId(""), "account-id");
        assertInvalid(p -> p.setAccountId("bad id"), "account-id");
        assertInvalid(p -> p.setTenantId(null), "BREAK_GLASS_TENANT_ID");
        assertInvalid(p -> p.setRegionIds(List.of()), "BREAK_GLASS_REGION_IDS");
        assertInvalid(p -> p.setCredentialFile(""), "BREAK_GLASS_CREDENTIAL_FILE");
        assertInvalid(p -> p.setSessionTtl(Duration.ofHours(25)), "不得超过 24 小时");
        assertInvalid(p -> p.setSessionTtl(Duration.ZERO), "BREAK_GLASS_SESSION_TTL");
        assertInvalid(p -> p.setApprovalTtl(Duration.ofMinutes(-1)), "BREAK_GLASS_APPROVAL_TTL");
        assertThatCode(() -> valid().validate(false, true)).doesNotThrowAnyException();
    }

    private static void assertInvalid(Consumer<BreakGlassProperties> mutation, String messagePart) {
        BreakGlassProperties properties = valid();
        mutation.accept(properties);
        assertThatThrownBy(() -> properties.validate(false, true))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining(messagePart);
    }

    private static BreakGlassProperties valid() {
        BreakGlassProperties properties = new BreakGlassProperties();
        properties.setEnabled(true);
        properties.setAccountId("break-glass");
        properties.setTenantId(TENANT);
        properties.setRegionIds(List.of(REGION));
        properties.setCredentialFile("/run/secrets/break_glass_credential.json");
        properties.setSessionTtl(Duration.ofHours(24));
        properties.setApprovalTtl(Duration.ofHours(1));
        return properties;
    }
}
