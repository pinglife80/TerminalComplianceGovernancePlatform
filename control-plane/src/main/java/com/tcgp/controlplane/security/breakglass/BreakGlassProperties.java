package com.tcgp.controlplane.security.breakglass;

import java.time.Duration;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;
import java.util.regex.Pattern;
import org.springframework.boot.context.properties.ConfigurationProperties;

/**
 * 本地 break-glass 应急账号配置，对应 ADR-0006 第 6 条与系统设计 §5.12。
 *
 * <p>默认关闭；启用时要求同时启用 OIDC、关闭测试身份请求头，并只允许单一应急账号与
 * 最长 24 小时激活窗口。凭证不在配置中保存，仅通过外部 KMS/Vault/Secret 挂载的校验器文件读取。
 */
@ConfigurationProperties(prefix = "tcgp.auth.break-glass")
public class BreakGlassProperties {

    public static final int REQUIRED_APPROVERS = 2;
    public static final Duration MAX_SESSION_TTL = Duration.ofHours(24);

    private static final Pattern ACCOUNT_ID_PATTERN = Pattern.compile("^[A-Za-z0-9._-]{1,64}$");

    private boolean enabled;
    private String accountId = "break-glass";
    private UUID tenantId;
    private List<UUID> regionIds = new ArrayList<>();
    private String credentialFile = "";
    private Duration sessionTtl = Duration.ofHours(24);
    private Duration approvalTtl = Duration.ofHours(1);

    /**
     * 启动配置断言。未启用时不校验，允许保持 fail-closed 基线。
     */
    public void validate(boolean trustedHeadersEnabled, boolean oidcEnabled) {
        if (!enabled) {
            return;
        }
        if (trustedHeadersEnabled) {
            throw new IllegalStateException(
                    "break-glass 与测试身份请求头不能同时启用，请关闭 TCGP_SECURITY_TRUSTED_HEADERS_ENABLED");
        }
        if (!oidcEnabled) {
            throw new IllegalStateException("启用 break-glass 必须同时启用 OIDC（AUTH_OIDC_ENABLED=true）");
        }
        String account = normalizedAccountId();
        if (!ACCOUNT_ID_PATTERN.matcher(account).matches()) {
            throw new IllegalStateException(
                    "tcgp.auth.break-glass.account-id 只能包含字母、数字、点、下划线、连字符且不超过 64 字符");
        }
        if (tenantId == null) {
            throw new IllegalStateException("BREAK_GLASS_TENANT_ID 不能为空");
        }
        if (regionIds == null || regionIds.isEmpty()) {
            throw new IllegalStateException("BREAK_GLASS_REGION_IDS 至少包含一个区域 UUID");
        }
        if (regionIds.stream().anyMatch(region -> region == null)) {
            throw new IllegalStateException("BREAK_GLASS_REGION_IDS 不得包含空值");
        }
        if (normalizedCredentialFile().isEmpty()) {
            throw new IllegalStateException("BREAK_GLASS_CREDENTIAL_FILE 不能为空");
        }
        requirePositive(sessionTtl, "BREAK_GLASS_SESSION_TTL");
        if (sessionTtl.compareTo(MAX_SESSION_TTL) > 0) {
            throw new IllegalStateException("BREAK_GLASS_SESSION_TTL 不得超过 24 小时");
        }
        requirePositive(approvalTtl, "BREAK_GLASS_APPROVAL_TTL");
        if (approvalTtl.compareTo(MAX_SESSION_TTL) > 0) {
            throw new IllegalStateException("BREAK_GLASS_APPROVAL_TTL 不得超过 24 小时");
        }
    }

    private static void requirePositive(Duration value, String name) {
        if (value == null || value.isZero() || value.isNegative()) {
            throw new IllegalStateException(name + " 必须大于 0");
        }
    }

    public String normalizedAccountId() {
        return accountId == null ? "" : accountId.trim();
    }

    public String normalizedCredentialFile() {
        return credentialFile == null ? "" : credentialFile.trim();
    }

    public boolean isEnabled() {
        return enabled;
    }

    public void setEnabled(boolean enabled) {
        this.enabled = enabled;
    }

    public String getAccountId() {
        return accountId;
    }

    public void setAccountId(String accountId) {
        this.accountId = accountId;
    }

    public UUID getTenantId() {
        return tenantId;
    }

    public void setTenantId(UUID tenantId) {
        this.tenantId = tenantId;
    }

    public List<UUID> getRegionIds() {
        return regionIds;
    }

    public void setRegionIds(List<UUID> regionIds) {
        this.regionIds = regionIds;
    }

    public String getCredentialFile() {
        return credentialFile;
    }

    public void setCredentialFile(String credentialFile) {
        this.credentialFile = credentialFile;
    }

    public Duration getSessionTtl() {
        return sessionTtl;
    }

    public void setSessionTtl(Duration sessionTtl) {
        this.sessionTtl = sessionTtl;
    }

    public Duration getApprovalTtl() {
        return approvalTtl;
    }

    public void setApprovalTtl(Duration approvalTtl) {
        this.approvalTtl = approvalTtl;
    }
}
