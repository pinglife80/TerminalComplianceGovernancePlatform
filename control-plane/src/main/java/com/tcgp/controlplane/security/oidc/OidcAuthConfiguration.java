package com.tcgp.controlplane.security.oidc;

import com.tcgp.controlplane.security.apikey.ApiKeyProperties;
import java.time.Clock;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

/**
 * 注册 OIDC 配置属性与时钟。
 */
@Configuration
@EnableConfigurationProperties({OidcAuthProperties.class, ApiKeyProperties.class})
public class OidcAuthConfiguration {

    @Bean
    @ConditionalOnMissingBean(Clock.class)
    public Clock oidcClock() {
        return Clock.systemUTC();
    }
}
