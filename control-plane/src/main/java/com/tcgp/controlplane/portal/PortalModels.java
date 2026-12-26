package com.tcgp.controlplane.portal;

import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.UUID;

/** M4-05 门户品牌、主题、文案、通知模板、术语表与版本流模型（FR-POR-02/03、NFR-I18N-01、系统设计 §5.12）。 */
public final class PortalModels {

    private PortalModels() {
    }

    public record PortalConfig(
            UUID tenantId,
            UUID regionId,
            String brandName,
            String logoText,
            String themePrimaryColor,
            String themeHeaderBg,
            String themeSiderBg,
            String defaultLocale,
            String timezone,
            Map<String, Map<String, String>> copy,
            int version,
            String updatedBy,
            Instant updatedAt,
            Map<String, String> notificationTemplates,
            Map<String, String> glossary) {

        /** 兼容既有 13 参构造（通知模板/术语表为空）。 */
        public PortalConfig(
                UUID tenantId,
                UUID regionId,
                String brandName,
                String logoText,
                String themePrimaryColor,
                String themeHeaderBg,
                String themeSiderBg,
                String defaultLocale,
                String timezone,
                Map<String, Map<String, String>> copy,
                int version,
                String updatedBy,
                Instant updatedAt) {
            this(
                    tenantId,
                    regionId,
                    brandName,
                    logoText,
                    themePrimaryColor,
                    themeHeaderBg,
                    themeSiderBg,
                    defaultLocale,
                    timezone,
                    copy,
                    version,
                    updatedBy,
                    updatedAt,
                    Map.of(),
                    Map.of());
        }

        public static PortalConfig defaults(UUID tenantId, UUID regionId) {
            return new PortalConfig(
                    tenantId,
                    regionId,
                    "终端合规治理平台",
                    "TCGP",
                    "#1f5eff",
                    "#0b1b3a",
                    "#0b1b3a",
                    "zh-CN",
                    "Asia/Shanghai",
                    Map.of(),
                    0,
                    null,
                    null,
                    Map.of(),
                    Map.of());
        }
    }

    public record PortalConfigUpdateRequest(
            String brandName,
            String logoText,
            String themePrimaryColor,
            String themeHeaderBg,
            String themeSiderBg,
            String defaultLocale,
            String timezone,
            Map<String, Map<String, String>> copy,
            Map<String, String> notificationTemplates,
            Map<String, String> glossary) {

        /** 兼容既有 8 参构造（未提供通知模板/术语表）。 */
        public PortalConfigUpdateRequest(
                String brandName,
                String logoText,
                String themePrimaryColor,
                String themeHeaderBg,
                String themeSiderBg,
                String defaultLocale,
                String timezone,
                Map<String, Map<String, String>> copy) {
            this(
                    brandName,
                    logoText,
                    themePrimaryColor,
                    themeHeaderBg,
                    themeSiderBg,
                    defaultLocale,
                    timezone,
                    copy,
                    null,
                    null);
        }
    }

    public record PortalConfigVersion(
            UUID tenantId,
            UUID regionId,
            int version,
            String status,
            PortalConfig config,
            Integer sourceVersion,
            String createdBy,
            Instant createdAt,
            String publishedBy,
            Instant publishedAt) {
    }

    public record PortalConfigPreview(
            PortalConfig config,
            List<String> changedFields) {
    }

    public record PortalRollbackRequest(
            Integer targetVersion,
            String reason) {
    }
}
