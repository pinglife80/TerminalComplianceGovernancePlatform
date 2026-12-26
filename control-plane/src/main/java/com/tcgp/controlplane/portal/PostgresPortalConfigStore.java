package com.tcgp.controlplane.portal;

import com.tcgp.controlplane.portal.PortalModels.PortalConfig;
import com.tcgp.controlplane.portal.PortalModels.PortalConfigVersion;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Component;
import tools.jackson.core.type.TypeReference;
import tools.jackson.databind.ObjectMapper;

/** 控制面 PostgreSQL 门户配置仓储（V17 当前配置 + V23 版本流/通知模板/术语表）。 */
@Component
@ConditionalOnProperty(
        name = "tcgp.portal.store",
        havingValue = "postgres",
        matchIfMissing = true)
public class PostgresPortalConfigStore implements PortalConfigStore {

    private static final TypeReference<Map<String, Map<String, String>>> COPY_TYPE =
            new TypeReference<>() {};
    private static final TypeReference<Map<String, String>> TEXT_MAP_TYPE =
            new TypeReference<>() {};
    private static final TypeReference<PortalConfig> CONFIG_TYPE =
            new TypeReference<>() {};

    private final JdbcTemplate jdbc;
    private final ObjectMapper objectMapper;

    public PostgresPortalConfigStore(JdbcTemplate jdbc, ObjectMapper objectMapper) {
        this.jdbc = jdbc;
        this.objectMapper = objectMapper;
    }

    @Override
    public void scope(UUID tenantId, UUID regionId) {
        jdbc.queryForObject(
                """
                SELECT set_config('app.tenant_id', ?, true)
                    || set_config('app.region_id', ?, true)
                """,
                String.class,
                tenantId.toString(),
                regionId.toString());
    }

    @Override
    public Optional<PortalConfig> find(UUID tenantId, UUID regionId) {
        return jdbc.query(
                        """
                        SELECT tenant_id, region_id, brand_name, logo_text, theme_primary_color,
                               theme_header_bg, theme_sider_bg, default_locale, timezone, copy,
                               version, updated_by, updated_at, notification_templates, glossary
                        FROM portal_config
                        WHERE tenant_id = ? AND region_id = ?
                        """,
                        this::map,
                        tenantId,
                        regionId)
                .stream()
                .findFirst();
    }

    @Override
    public PortalConfig save(PortalConfig config) {
        String copyJson = objectMapper.writeValueAsString(
                config.copy() == null ? Map.of() : config.copy());
        String templatesJson = objectMapper.writeValueAsString(
                config.notificationTemplates() == null ? Map.of() : config.notificationTemplates());
        String glossaryJson = objectMapper.writeValueAsString(
                config.glossary() == null ? Map.of() : config.glossary());
        jdbc.update(
                """
                INSERT INTO portal_config
                    (tenant_id, region_id, brand_name, logo_text, theme_primary_color,
                     theme_header_bg, theme_sider_bg, default_locale, timezone, copy,
                     version, updated_by, updated_at, notification_templates, glossary)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?, ?, ?, ?::jsonb, ?::jsonb)
                ON CONFLICT (tenant_id, region_id) DO UPDATE SET
                    brand_name = EXCLUDED.brand_name,
                    logo_text = EXCLUDED.logo_text,
                    theme_primary_color = EXCLUDED.theme_primary_color,
                    theme_header_bg = EXCLUDED.theme_header_bg,
                    theme_sider_bg = EXCLUDED.theme_sider_bg,
                    default_locale = EXCLUDED.default_locale,
                    timezone = EXCLUDED.timezone,
                    copy = EXCLUDED.copy,
                    version = EXCLUDED.version,
                    updated_by = EXCLUDED.updated_by,
                    updated_at = EXCLUDED.updated_at,
                    notification_templates = EXCLUDED.notification_templates,
                    glossary = EXCLUDED.glossary
                """,
                config.tenantId(),
                config.regionId(),
                config.brandName(),
                config.logoText(),
                config.themePrimaryColor(),
                config.themeHeaderBg(),
                config.themeSiderBg(),
                config.defaultLocale(),
                config.timezone(),
                copyJson,
                config.version(),
                config.updatedBy(),
                Timestamp.from(config.updatedAt()),
                templatesJson,
                glossaryJson);
        return config;
    }

    @Override
    public List<PortalConfigVersion> listVersions(UUID tenantId, UUID regionId) {
        return jdbc.query(
                """
                SELECT tenant_id, region_id, version, status, config, source_version,
                       created_by, created_at, published_by, published_at
                FROM portal_config_version
                WHERE tenant_id = ? AND region_id = ?
                ORDER BY version DESC
                """,
                this::mapVersion,
                tenantId,
                regionId);
    }

    @Override
    public Optional<PortalConfigVersion> findVersion(UUID tenantId, UUID regionId, int version) {
        return jdbc.query(
                        """
                        SELECT tenant_id, region_id, version, status, config, source_version,
                               created_by, created_at, published_by, published_at
                        FROM portal_config_version
                        WHERE tenant_id = ? AND region_id = ? AND version = ?
                        """,
                        this::mapVersion,
                        tenantId,
                        regionId,
                        version)
                .stream()
                .findFirst();
    }

    @Override
    public PortalConfigVersion saveVersion(PortalConfigVersion version) {
        jdbc.update(
                """
                INSERT INTO portal_config_version
                    (tenant_id, region_id, version, status, config, source_version,
                     created_by, created_at, published_by, published_at)
                VALUES (?, ?, ?, ?, ?::jsonb, ?, ?, ?, ?, ?)
                ON CONFLICT (tenant_id, region_id, version) DO NOTHING
                """,
                version.tenantId(),
                version.regionId(),
                version.version(),
                version.status(),
                objectMapper.writeValueAsString(version.config()),
                version.sourceVersion(),
                version.createdBy(),
                Timestamp.from(version.createdAt()),
                version.publishedBy(),
                version.publishedAt() == null ? null : Timestamp.from(version.publishedAt()));
        return version;
    }

    @Override
    public void updateVersionStatus(
            UUID tenantId,
            UUID regionId,
            int version,
            String status,
            String publishedBy,
            Instant publishedAt) {
        jdbc.update(
                """
                UPDATE portal_config_version
                SET status = ?, published_by = ?, published_at = ?
                WHERE tenant_id = ? AND region_id = ? AND version = ?
                """,
                status,
                publishedBy,
                publishedAt == null ? null : Timestamp.from(publishedAt),
                tenantId,
                regionId,
                version);
    }

    @Override
    public void supersedePublishedVersions(UUID tenantId, UUID regionId, int exceptVersion) {
        jdbc.update(
                """
                UPDATE portal_config_version
                SET status = 'SUPERSEDED'
                WHERE tenant_id = ? AND region_id = ? AND status = 'PUBLISHED' AND version <> ?
                """,
                tenantId,
                regionId,
                exceptVersion);
    }

    @Override
    public int maxVersion(UUID tenantId, UUID regionId) {
        Integer max = jdbc.queryForObject(
                """
                SELECT GREATEST(
                    COALESCE((SELECT MAX(version) FROM portal_config_version
                              WHERE tenant_id = ? AND region_id = ?), 0),
                    COALESCE((SELECT version FROM portal_config
                              WHERE tenant_id = ? AND region_id = ?), 0)
                )
                """,
                Integer.class,
                tenantId,
                regionId,
                tenantId,
                regionId);
        return max == null ? 0 : max;
    }

    private PortalConfig map(ResultSet rs, int rowNum) throws SQLException {
        Timestamp updatedAt = rs.getTimestamp("updated_at");
        return new PortalConfig(
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("brand_name"),
                rs.getString("logo_text"),
                rs.getString("theme_primary_color"),
                rs.getString("theme_header_bg"),
                rs.getString("theme_sider_bg"),
                rs.getString("default_locale"),
                rs.getString("timezone"),
                readCopy(rs.getString("copy")),
                rs.getInt("version"),
                rs.getString("updated_by"),
                updatedAt == null ? null : updatedAt.toInstant(),
                readTextMap(rs.getString("notification_templates")),
                readTextMap(rs.getString("glossary")));
    }

    private PortalConfigVersion mapVersion(ResultSet rs, int rowNum) throws SQLException {
        Timestamp createdAt = rs.getTimestamp("created_at");
        Timestamp publishedAt = rs.getTimestamp("published_at");
        int source = rs.getInt("source_version");
        Integer sourceVersion = rs.wasNull() ? null : source;
        return new PortalConfigVersion(
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getInt("version"),
                rs.getString("status"),
                objectMapper.readValue(rs.getString("config"), CONFIG_TYPE),
                sourceVersion,
                rs.getString("created_by"),
                createdAt == null ? null : createdAt.toInstant(),
                rs.getString("published_by"),
                publishedAt == null ? null : publishedAt.toInstant());
    }

    private Map<String, Map<String, String>> readCopy(String raw) {
        Map<String, Map<String, String>> copy = new LinkedHashMap<>();
        if (raw != null && !raw.isBlank()) {
            Map<String, Map<String, String>> parsed = objectMapper.readValue(raw, COPY_TYPE);
            if (parsed != null) {
                copy.putAll(parsed);
            }
        }
        return copy;
    }

    private Map<String, String> readTextMap(String raw) {
        Map<String, String> values = new LinkedHashMap<>();
        if (raw != null && !raw.isBlank()) {
            Map<String, String> parsed = objectMapper.readValue(raw, TEXT_MAP_TYPE);
            if (parsed != null) {
                values.putAll(parsed);
            }
        }
        return values;
    }
}
