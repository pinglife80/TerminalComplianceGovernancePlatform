package com.tcgp.controlplane.security.apikey;

import java.time.Duration;
import org.springframework.boot.context.properties.ConfigurationProperties;

/**
 * 机器身份 API Key 配置（FR-GOV-03、系统设计 §5.11/§8.2/§8.4）。
 *
 * <p>默认要求 mTLS 客户端证书（{@code require-mtls=true}），仅本地 demo/测试 profile 覆写为 false；
 * 有效期默认 180 天且不允许超过 180 天，过期即拒绝认证。
 */
@ConfigurationProperties(prefix = "tcgp.auth.api-key")
public class ApiKeyProperties {

    public static final Duration MAX_TTL = Duration.ofDays(180);

    private boolean enabled = true;
    private Duration ttl = Duration.ofDays(180);
    private boolean requireMtls = true;

    public boolean isEnabled() {
        return enabled;
    }

    public void setEnabled(boolean enabled) {
        this.enabled = enabled;
    }

    public Duration getTtl() {
        return ttl;
    }

    public void setTtl(Duration ttl) {
        this.ttl = ttl;
    }

    public boolean isRequireMtls() {
        return requireMtls;
    }

    public void setRequireMtls(boolean requireMtls) {
        this.requireMtls = requireMtls;
    }

    public Duration effectiveTtl() {
        if (ttl == null || ttl.isZero() || ttl.isNegative() || ttl.compareTo(MAX_TTL) > 0) {
            return MAX_TTL;
        }
        return ttl;
    }
}
