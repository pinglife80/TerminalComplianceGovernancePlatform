package com.tcgp.controlplane.security.oidc;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;

/**
 * 启用 OIDC 时的启动配置断言：与测试身份请求头互斥、必填项完整、Cookie 安全。
 */
@Component
public class OidcConfigurationAssertion {

    public OidcConfigurationAssertion(
            OidcAuthProperties properties,
            @Value("${tcgp.security.trusted-headers-enabled:false}") boolean trustedHeadersEnabled) {
        properties.validate(trustedHeadersEnabled);
    }
}
