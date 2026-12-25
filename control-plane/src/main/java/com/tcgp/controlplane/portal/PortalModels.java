package com.tcgp.controlplane.portal;

import java.time.Instant;
import java.util.Map;
import java.util.UUID;

/** M4-05 门户品牌、主题与文案配置模型（FR-POR-02/03、NFR-I18N-01、系统设计 §5.12）。 */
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
            Instant updatedAt) {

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
                    null);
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
            Map<String, Map<String, String>> copy) {
    }
}
