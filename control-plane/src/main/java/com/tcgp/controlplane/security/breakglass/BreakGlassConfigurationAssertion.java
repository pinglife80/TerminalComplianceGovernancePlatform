package com.tcgp.controlplane.security.breakglass;

import com.tcgp.controlplane.security.oidc.OidcAuthProperties;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;

/** 启用 break-glass 时的启动配置断言：必须启用 OIDC、关闭测试请求头且参数安全完整。 */
@Component
public class BreakGlassConfigurationAssertion {

    public BreakGlassConfigurationAssertion(
            BreakGlassProperties properties,
            OidcAuthProperties oidcProperties,
            @Value("${tcgp.security.trusted-headers-enabled:false}") boolean trustedHeadersEnabled) {
        properties.validate(trustedHeadersEnabled, oidcProperties.isEnabled());
    }
}
