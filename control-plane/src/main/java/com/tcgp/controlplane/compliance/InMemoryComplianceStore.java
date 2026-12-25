package com.tcgp.controlplane.compliance;

import com.tcgp.controlplane.compliance.ComplianceExceptions.Conflict;
import com.tcgp.controlplane.compliance.ComplianceModels.Clause;
import com.tcgp.controlplane.compliance.ComplianceModels.Profile;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfileVersion;
import com.tcgp.controlplane.compliance.ComplianceModels.RuleTemplate;
import com.tcgp.controlplane.compliance.ComplianceModels.Standard;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** 合规标准库内存仓储：仅用于本地 demo/测试；生产使用 PostgreSQL 仓储。 */
@Component
@ConditionalOnProperty(name = "tcgp.compliance.store", havingValue = "memory")
public class InMemoryComplianceStore implements ComplianceStore {

    private final Map<String, Standard> standards = new LinkedHashMap<>();
    private final Map<String, Clause> clauses = new LinkedHashMap<>();
    private final Map<String, List<RuleTemplate>> templates = new LinkedHashMap<>();
    private final Map<UUID, Profile> profiles = new LinkedHashMap<>();
    private final Map<String, ProfileVersion> versions = new LinkedHashMap<>();

    public InMemoryComplianceStore() {
        seedCatalog(ComplianceSeed.standards(), ComplianceSeed.clauses(), ComplianceSeed.templates());
    }

    @Override
    public synchronized void seedCatalog(
            List<Standard> seedStandards,
            List<Clause> seedClauses,
            List<RuleTemplate> seedTemplates) {
        seedStandards.forEach(item -> standards.putIfAbsent(item.code(), item));
        seedClauses.forEach(item -> clauses.putIfAbsent(clauseKey(item.standardCode(), item.clauseId()), item));
        seedTemplates.forEach(item -> {
            List<RuleTemplate> existing = templates.computeIfAbsent(
                    templateKey(item.standardCode(), item.templateKey()), ignored -> new ArrayList<>());
            boolean present = existing.stream().anyMatch(candidate -> candidate.version() == item.version());
            if (!present) {
                existing.add(item);
                existing.sort(Comparator.comparingInt(RuleTemplate::version));
            }
        });
    }

    @Override
    public synchronized List<Standard> listStandards() {
        return List.copyOf(standards.values());
    }

    @Override
    public synchronized Optional<Standard> findStandard(String code) {
        return Optional.ofNullable(standards.get(code));
    }

    @Override
    public synchronized List<Clause> listClauses(String standardCode) {
        return clauses.values().stream()
                .filter(item -> item.standardCode().equals(standardCode))
                .sorted(Comparator.comparingInt(Clause::sortOrder).thenComparing(Clause::clauseId))
                .toList();
    }

    @Override
    public synchronized Optional<Clause> findClause(String standardCode, String clauseId) {
        return Optional.ofNullable(clauses.get(clauseKey(standardCode, clauseId)));
    }

    @Override
    public synchronized List<RuleTemplate> listLatestTemplates(String standardCode, String clauseId) {
        Map<String, RuleTemplate> latest = new LinkedHashMap<>();
        templates.forEach((key, chain) -> {
            if (chain.isEmpty()) {
                return;
            }
            RuleTemplate newest = chain.get(chain.size() - 1);
            if (standardCode != null && !newest.standardCode().equals(standardCode)) {
                return;
            }
            if (clauseId != null && !newest.clauseId().equals(clauseId)) {
                return;
            }
            latest.put(key, newest);
        });
        return latest.values().stream()
                .sorted(Comparator.comparing(RuleTemplate::standardCode)
                        .thenComparing(RuleTemplate::clauseId)
                        .thenComparing(RuleTemplate::templateKey))
                .toList();
    }

    @Override
    public synchronized List<RuleTemplate> listTemplateVersions(String standardCode, String templateKey) {
        return List.copyOf(templates.getOrDefault(templateKey(standardCode, templateKey), List.of()));
    }

    @Override
    public synchronized Optional<RuleTemplate> findLatestTemplate(String standardCode, String templateKey) {
        List<RuleTemplate> chain = templates.getOrDefault(templateKey(standardCode, templateKey), List.of());
        return chain.isEmpty() ? Optional.empty() : Optional.of(chain.get(chain.size() - 1));
    }

    @Override
    public synchronized Optional<RuleTemplate> findTemplate(
            String standardCode, String templateKey, int version) {
        return templates.getOrDefault(templateKey(standardCode, templateKey), List.of()).stream()
                .filter(item -> item.version() == version)
                .findFirst();
    }

    @Override
    public synchronized void lockTemplate(String standardCode, String templateKey) {
        // 内存 profile 由服务层同步与 synchronized 保证单实例写入。
    }

    @Override
    public synchronized RuleTemplate insertTemplate(RuleTemplate template) {
        List<RuleTemplate> chain = templates.computeIfAbsent(
                templateKey(template.standardCode(), template.templateKey()), ignored -> new ArrayList<>());
        boolean duplicate = chain.stream().anyMatch(item -> item.version() == template.version());
        if (duplicate) {
            throw new Conflict("合规模板版本已存在: " + template.standardCode()
                    + "/" + template.templateKey() + "@v" + template.version());
        }
        chain.add(template);
        chain.sort(Comparator.comparingInt(RuleTemplate::version));
        return template;
    }

    @Override
    public synchronized void scope(UUID tenantId, UUID regionId) {
        // 所有内存键均显式包含租户与区域。
    }

    @Override
    public synchronized void lockProfile(UUID tenantId, UUID regionId, String key) {
    }

    @Override
    public synchronized Optional<Profile> findProfile(UUID tenantId, UUID regionId, UUID profileId) {
        return Optional.ofNullable(profiles.get(profileId))
                .filter(item -> item.tenantId().equals(tenantId) && item.regionId().equals(regionId));
    }

    @Override
    public synchronized Optional<Profile> findProfileByName(
            UUID tenantId, UUID regionId, String standardCode, String name) {
        return profiles.values().stream()
                .filter(item -> item.tenantId().equals(tenantId)
                        && item.regionId().equals(regionId)
                        && item.standardCode().equals(standardCode)
                        && item.name().equals(name))
                .findFirst();
    }

    @Override
    public synchronized List<Profile> listProfiles(
            UUID tenantId, UUID regionId, String standardCode) {
        return profiles.values().stream()
                .filter(item -> item.tenantId().equals(tenantId) && item.regionId().equals(regionId))
                .filter(item -> standardCode == null || item.standardCode().equals(standardCode))
                .sorted(Comparator.comparing(Profile::updatedAt).reversed()
                        .thenComparing(Profile::id))
                .toList();
    }

    @Override
    public synchronized void insertProfile(Profile profile) {
        boolean duplicate = profiles.values().stream().anyMatch(item ->
                item.tenantId().equals(profile.tenantId())
                        && item.regionId().equals(profile.regionId())
                        && item.standardCode().equals(profile.standardCode())
                        && item.name().equals(profile.name()));
        if (duplicate) {
            throw new Conflict("合规 Profile 名称已存在: " + profile.name());
        }
        profiles.put(profile.id(), profile);
    }

    @Override
    public synchronized void updateProfile(Profile profile) {
        Profile existing = profiles.get(profile.id());
        if (existing == null
                || !existing.tenantId().equals(profile.tenantId())
                || !existing.regionId().equals(profile.regionId())) {
            throw new Conflict("合规 Profile 不存在或已变更: " + profile.id());
        }
        profiles.put(profile.id(), profile);
    }

    @Override
    public synchronized Optional<ProfileVersion> findVersion(
            UUID tenantId, UUID regionId, UUID profileId, int version) {
        ProfileVersion item = versions.get(versionKey(profileId, version));
        return Optional.ofNullable(item)
                .filter(candidate -> candidate.tenantId().equals(tenantId)
                        && candidate.regionId().equals(regionId));
    }

    @Override
    public synchronized Optional<ProfileVersion> latestVersion(
            UUID tenantId, UUID regionId, UUID profileId) {
        return versions.values().stream()
                .filter(item -> item.tenantId().equals(tenantId)
                        && item.regionId().equals(regionId)
                        && item.profileId().equals(profileId))
                .max(Comparator.comparingInt(ProfileVersion::version));
    }

    @Override
    public synchronized List<ProfileVersion> listVersions(
            UUID tenantId, UUID regionId, UUID profileId) {
        return versions.values().stream()
                .filter(item -> item.tenantId().equals(tenantId)
                        && item.regionId().equals(regionId)
                        && item.profileId().equals(profileId))
                .sorted(Comparator.comparingInt(ProfileVersion::version))
                .toList();
    }

    @Override
    public synchronized void insertVersion(ProfileVersion version) {
        String key = versionKey(version.profileId(), version.version());
        if (versions.containsKey(key)) {
            throw new Conflict("合规 Profile 版本已存在: v" + version.version());
        }
        versions.put(key, version);
    }

    @Override
    public synchronized void updateVersion(ProfileVersion version) {
        String key = versionKey(version.profileId(), version.version());
        ProfileVersion existing = versions.get(key);
        if (existing == null) {
            throw new Conflict("合规 Profile 版本不存在: v" + version.version());
        }
        if (!Objects.equals(existing.tailoring(), version.tailoring())
                || !existing.tenantId().equals(version.tenantId())
                || !existing.regionId().equals(version.regionId())) {
            throw new Conflict("合规 Profile 版本快照不可修改");
        }
        versions.put(key, version);
    }

    private static String clauseKey(String standardCode, String clauseId) {
        return standardCode + "|" + clauseId;
    }

    private static String templateKey(String standardCode, String templateKey) {
        return standardCode + "|" + templateKey;
    }

    private static String versionKey(UUID profileId, int version) {
        return profileId + "#" + version;
    }
}
