package com.tcgp.controlplane.node;

import java.time.Duration;
import org.springframework.boot.context.properties.ConfigurationProperties;

/**
 * 节点治理配置（FR-GOV-04、系统设计 §5.11/§8.1）：默认要求 mTLS 客户端证书；
 * 一次性注册令牌由 ADMIN 经 API 签发并绑定租户/区域；bootstrap-token 仅用于本地 demo。
 */
@ConfigurationProperties(prefix = "tcgp.node")
public class NodeProperties {

    private boolean requireMtls = true;
    private String bootstrapToken = "";
    private Duration heartbeatTimeout = Duration.ofSeconds(90);

    public boolean isRequireMtls() {
        return requireMtls;
    }

    public void setRequireMtls(boolean requireMtls) {
        this.requireMtls = requireMtls;
    }

    public String getBootstrapToken() {
        return bootstrapToken == null ? "" : bootstrapToken;
    }

    public void setBootstrapToken(String bootstrapToken) {
        this.bootstrapToken = bootstrapToken;
    }

    public Duration getHeartbeatTimeout() {
        return heartbeatTimeout;
    }

    public void setHeartbeatTimeout(Duration heartbeatTimeout) {
        this.heartbeatTimeout = heartbeatTimeout;
    }

    public Duration effectiveHeartbeatTimeout() {
        if (heartbeatTimeout == null || heartbeatTimeout.isZero() || heartbeatTimeout.isNegative()) {
            return Duration.ofSeconds(90);
        }
        return heartbeatTimeout;
    }
}
