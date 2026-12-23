package com.tcgp.controlplane.security.breakglass;

import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.Configuration;

/** 注册 break-glass 配置属性。 */
@Configuration
@EnableConfigurationProperties(BreakGlassProperties.class)
public class BreakGlassConfiguration {
}
