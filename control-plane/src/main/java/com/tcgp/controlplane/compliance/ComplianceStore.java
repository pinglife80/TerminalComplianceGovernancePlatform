package com.tcgp.controlplane.compliance;

import com.tcgp.controlplane.compliance.ComplianceModels.Clause;
import com.tcgp.controlplane.compliance.ComplianceModels.Profile;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfileVersion;
import com.tcgp.controlplane.compliance.ComplianceModels.RuleTemplate;
import com.tcgp.controlplane.compliance.ComplianceModels.Standard;
import java.util.List;
import java.util.Optional;
import java.util.UUID;

/**
 * 合规标准库仓储：标准/条款/模板为 L1 公开目录；Profile 与版本按租户、区域隔离（RLS）。
 */
public interface ComplianceStore {

    void seedCatalog(List<Standard> standards, List<Clause> clauses, List<RuleTemplate> templates);

    List<Standard> listStandards();

    Optional<Standard> findStandard(String code);

    List<Clause> listClauses(String standardCode);

    Optional<Clause> findClause(String standardCode, String clauseId);

    /** 返回每个 templateKey 最新版本的模板，可按标准与条款过滤。 */
    List<RuleTemplate> listLatestTemplates(String standardCode, String clauseId);

    List<RuleTemplate> listTemplateVersions(String standardCode, String templateKey);

    Optional<RuleTemplate> findLatestTemplate(String standardCode, String templateKey);

    Optional<RuleTemplate> findTemplate(String standardCode, String templateKey, int version);

    void lockTemplate(String standardCode, String templateKey);

    RuleTemplate insertTemplate(RuleTemplate template);

    void scope(UUID tenantId, UUID regionId);

    void lockProfile(UUID tenantId, UUID regionId, String key);

    Optional<Profile> findProfile(UUID tenantId, UUID regionId, UUID profileId);

    Optional<Profile> findProfileByName(
            UUID tenantId, UUID regionId, String standardCode, String name);

    List<Profile> listProfiles(UUID tenantId, UUID regionId, String standardCode);

    void insertProfile(Profile profile);

    void updateProfile(Profile profile);

    Optional<ProfileVersion> findVersion(
            UUID tenantId, UUID regionId, UUID profileId, int version);

    Optional<ProfileVersion> latestVersion(UUID tenantId, UUID regionId, UUID profileId);

    List<ProfileVersion> listVersions(UUID tenantId, UUID regionId, UUID profileId);

    void insertVersion(ProfileVersion version);

    void updateVersion(ProfileVersion version);
}
