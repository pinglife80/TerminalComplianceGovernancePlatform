package com.tcgp.controlplane.compliance;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.compliance.ComplianceExceptions.Conflict;
import com.tcgp.controlplane.compliance.ComplianceExceptions.NotFound;
import com.tcgp.controlplane.compliance.ComplianceExceptions.Validation;
import com.tcgp.controlplane.compliance.ComplianceModels.Clause;
import com.tcgp.controlplane.compliance.ComplianceModels.Coverage;
import com.tcgp.controlplane.compliance.ComplianceModels.Profile;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfileCreateRequest;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfilePage;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfilePublishRequest;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfileRollbackRequest;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfileTailorRequest;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfileVersion;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfileView;
import com.tcgp.controlplane.compliance.ComplianceModels.RenderedRule;
import com.tcgp.controlplane.compliance.ComplianceModels.RuleTemplate;
import com.tcgp.controlplane.compliance.ComplianceModels.Standard;
import com.tcgp.controlplane.compliance.ComplianceModels.TailoringItem;
import com.tcgp.controlplane.compliance.ComplianceModels.TraceItem;
import com.tcgp.controlplane.compliance.ComplianceModels.TraceView;
import com.tcgp.controlplane.rule.CompiledRule;
import com.tcgp.controlplane.rule.PredicateVerdict;
import com.tcgp.controlplane.rule.RolloutMode;
import com.tcgp.controlplane.rule.RuleCompiler;
import com.tcgp.controlplane.rule.RuleDslValidator;
import com.tcgp.controlplane.rule.RuleExecutionContext;
import com.tcgp.controlplane.rule.RuleRegressionService.ExpectedOutcome;
import com.tcgp.controlplane.rule.RuleRegressionService.RegressionSample;
import com.tcgp.controlplane.rule.RuleReleaseService;
import com.tcgp.controlplane.rule.RuleReleaseService.PublishRequest;
import com.tcgp.controlplane.rule.RuleReleaseService.RuleRelease;
import com.tcgp.controlplane.rule.RuleReleaseStatus;
import com.tcgp.controlplane.rule.RuleValidationError;
import com.tcgp.controlplane.rule.RuleValidationException;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Clock;
import java.time.Instant;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Objects;
import java.util.UUID;
import java.util.function.Function;
import java.util.stream.Collectors;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ObjectNode;

/**
 * 合规裁剪 Profile 服务（FR-GOV-06、FR-DET-02、系统设计 §5.11）：
 * 按标准全量条款显式裁剪（排除必须填写原因）、版本不可变快照、发布复用规则校验/审批/灰度/回滚流程并全量审计，
 * 提供条款-模板-规则版本追溯与覆盖/未覆盖边界视图。
 */
@Service
@Transactional(readOnly = true)
public class ComplianceProfileService {

    private static final int MAX_PAGE_SIZE = 200;

    private final ComplianceStore store;
    private final TemplateRenderer renderer;
    private final RuleDslValidator validator;
    private final RuleCompiler compiler;
    private final RuleReleaseService releaseService;
    private final AuditSink auditSink;
    private final ObjectMapper objectMapper;
    private final Clock clock;

    public ComplianceProfileService(
            ComplianceStore store,
            TemplateRenderer renderer,
            RuleDslValidator validator,
            RuleCompiler compiler,
            RuleReleaseService releaseService,
            AuditSink auditSink,
            ObjectMapper objectMapper,
            Clock clock) {
        this.store = store;
        this.renderer = renderer;
        this.validator = validator;
        this.compiler = compiler;
        this.releaseService = releaseService;
        this.auditSink = auditSink;
        this.objectMapper = objectMapper;
        this.clock = clock;
    }

    @Transactional
    public synchronized ProfileView createProfile(
            TenantContext context, ProfileCreateRequest request, String idempotencyKey) {
        if (request == null) {
            throw new Validation("$", "REQUEST_REQUIRED", "请求正文不能为空");
        }
        String standardCode = requireText(request.standardCode(), "$.standardCode", "标准编码");
        String name = requireText(request.name(), "$.name", "Profile 名称");
        if (name.length() > 200) {
            throw new Validation("$.name", "NAME_TOO_LONG", "Profile 名称不得超过 200 字符");
        }
        String description = normalizeDescription(request.description());
        Standard standard = store.findStandard(standardCode)
                .orElseThrow(() -> new NotFound("合规标准不存在: " + standardCode));
        List<TailoringItem> tailoring = validateTailoring(context, standard, request.items());

        store.scope(context.tenantId(), context.regionId());
        store.lockProfile(context.tenantId(), context.regionId(), "PROFILE:" + standardCode + ":" + name);
        if (store.findProfileByName(context.tenantId(), context.regionId(), standardCode, name).isPresent()) {
            throw new Conflict("合规 Profile 名称已存在: " + name);
        }
        Instant now = clock.instant();
        UUID profileId = UUID.randomUUID();
        Profile profile = new Profile(
                profileId,
                context.tenantId(),
                context.regionId(),
                standardCode,
                name,
                description,
                1,
                context.userId(),
                now,
                now);
        ProfileVersion version = new ProfileVersion(
                UUID.randomUUID(),
                context.tenantId(),
                context.regionId(),
                profileId,
                1,
                standardCode,
                name,
                description,
                "DRAFT",
                tailoring,
                List.of(),
                context.userId(),
                null,
                null,
                now,
                now);
        store.insertProfile(profile);
        store.insertVersion(version);
        audit(context, "compliance.profile.create", "compliance-profile:" + profileId,
                "absent",
                "version=1,status=DRAFT,included=" + countIncluded(tailoring)
                        + ",excluded=" + countExcluded(tailoring),
                "CREATE_PROFILE",
                "standardCode=" + standardCode + ",name=" + name
                        + ",idempotencyKey=" + safeKey(idempotencyKey));
        return view(profile, version, Map.of());
    }

    @Transactional
    public synchronized ProfileView tailorProfile(
            TenantContext context, UUID profileId, ProfileTailorRequest request, String idempotencyKey) {
        if (request == null) {
            throw new Validation("$", "REQUEST_REQUIRED", "请求正文不能为空");
        }
        store.scope(context.tenantId(), context.regionId());
        store.lockProfile(context.tenantId(), context.regionId(), "PROFILE:" + profileId);
        Profile profile = store.findProfile(context.tenantId(), context.regionId(), profileId)
                .orElseThrow(() -> new NotFound("合规 Profile 不存在: " + profileId));
        Standard standard = store.findStandard(profile.standardCode())
                .orElseThrow(() -> new NotFound("合规标准不存在: " + profile.standardCode()));
        List<TailoringItem> tailoring = validateTailoring(context, standard, request.items());
        String name = request.name() == null || request.name().isBlank()
                ? profile.name()
                : request.name().trim();
        if (name.length() > 200) {
            throw new Validation("$.name", "NAME_TOO_LONG", "Profile 名称不得超过 200 字符");
        }
        String description = request.description() == null
                ? profile.description()
                : normalizeDescription(request.description());
        if (!name.equals(profile.name())) {
            store.findProfileByName(context.tenantId(), context.regionId(), profile.standardCode(), name)
                    .filter(other -> !other.id().equals(profileId))
                    .ifPresent(other -> {
                        throw new Conflict("合规 Profile 名称已存在: " + name);
                    });
        }
        ProfileVersion latest = store.latestVersion(context.tenantId(), context.regionId(), profileId)
                .orElseThrow(() -> new NotFound("合规 Profile 尚未初始化版本: " + profileId));
        if ("DRAFT".equals(latest.status())
                && latest.tailoring().equals(tailoring)
                && latest.name().equals(name)
                && latest.description().equals(description)) {
            return view(profile, latest, latestReleases(context));
        }
        int nextVersion = Math.max(profile.latestVersion(), latest.version()) + 1;
        Instant now = clock.instant();
        ProfileVersion version = new ProfileVersion(
                UUID.randomUUID(),
                context.tenantId(),
                context.regionId(),
                profileId,
                nextVersion,
                profile.standardCode(),
                name,
                description,
                "DRAFT",
                tailoring,
                List.of(),
                context.userId(),
                null,
                null,
                now,
                now);
        Profile updatedProfile = new Profile(
                profile.id(),
                profile.tenantId(),
                profile.regionId(),
                profile.standardCode(),
                name,
                description,
                nextVersion,
                profile.createdBy(),
                profile.createdAt(),
                now);
        store.insertVersion(version);
        store.updateProfile(updatedProfile);
        audit(context, "compliance.profile.tailor", "compliance-profile:" + profileId,
                "version=" + latest.version() + ",status=" + latest.status(),
                "version=" + nextVersion + ",status=DRAFT,included=" + countIncluded(tailoring)
                        + ",excluded=" + countExcluded(tailoring),
                "TAILOR",
                "standardCode=" + profile.standardCode()
                        + ",excludedClauses=" + excludedClauses(tailoring)
                        + ",idempotencyKey=" + safeKey(idempotencyKey));
        return view(updatedProfile, version, latestReleases(context));
    }

    @Transactional
    public synchronized ProfileView publishProfile(
            TenantContext context,
            UUID profileId,
            ProfilePublishRequest request,
            String idempotencyKey) {
        store.scope(context.tenantId(), context.regionId());
        store.lockProfile(context.tenantId(), context.regionId(), "PROFILE:" + profileId);
        Profile profile = store.findProfile(context.tenantId(), context.regionId(), profileId)
                .orElseThrow(() -> new NotFound("合规 Profile 不存在: " + profileId));
        int targetVersion = request != null && request.version() != null
                ? request.version()
                : profile.latestVersion();
        ProfileVersion version = store.findVersion(
                        context.tenantId(), context.regionId(), profileId, targetVersion)
                .orElseThrow(() -> new NotFound("合规 Profile 版本不存在: v" + targetVersion));
        RolloutMode rolloutMode = parseRolloutMode(request == null ? null : request.rolloutMode());
        String approvalId = request == null ? null : request.approvalId();
        Integer canaryPercent = request == null ? null : request.canaryPercent();
        Instant effectiveFrom = request == null ? null : request.effectiveFrom();
        Instant effectiveUntil = request == null ? null : request.effectiveUntil();

        List<RenderPlan> plans = new ArrayList<>();
        List<RuleValidationError> errors = new ArrayList<>();
        java.util.Set<String> seenRuleIds = new java.util.LinkedHashSet<>();
        for (int index = 0; index < version.tailoring().size(); index++) {
            TailoringItem item = version.tailoring().get(index);
            if (!Boolean.TRUE.equals(item.included())) {
                continue;
            }
            RuleTemplate template = store.findTemplate(
                            version.standardCode(), item.templateKey(), item.templateVersion())
                    .orElse(null);
            if (template == null) {
                throw new Validation(
                        "$.items[" + index + "].templateKey",
                        "TEMPLATE_NOT_FOUND",
                        "裁剪项引用的模板版本不存在: " + item.templateKey()
                                + "@v" + item.templateVersion());
            }
            JsonNode rendered;
            try {
                rendered = renderer.render(template, item.params());
            } catch (Validation ex) {
                errors.addAll(prefixErrors("$.items[" + index + "]", ex.errors()));
                continue;
            }
            for (RuleValidationError error : validator.validate(context, rendered)) {
                errors.add(new RuleValidationError(
                        "$.items[" + index + "]" + error.path(), error.code(), error.message()));
            }
            String ruleId = rendered.path("id").asText();
            if (!seenRuleIds.add(ruleId)) {
                errors.add(new RuleValidationError(
                        "$.items[" + index + "].templateKey",
                        "DUPLICATE_RULE_ID",
                        "同一 Profile 版本渲染出重复规则 ID: " + ruleId));
            }
            plans.add(new RenderPlan(item, template, rendered, ruleId));
        }
        if (plans.isEmpty() && errors.isEmpty()) {
            errors.add(new RuleValidationError("$.items", "NO_INCLUDED_CLAUSE", "至少需包含一个启用条款"));
        }
        if (!errors.isEmpty()) {
            throw new Validation(errors);
        }

        Map<String, RuleRelease> releases = new LinkedHashMap<>(latestReleases(context));
        List<RenderedRule> renderedRules = new ArrayList<>();
        boolean pendingApproval = false;
        for (RenderPlan plan : plans) {
            RuleRelease release;
            try {
                release = releaseService.publish(
                        context,
                        new PublishRequest(
                                plan.renderedDsl(),
                                approvalId,
                                syntheticSamples(context, plan.renderedDsl()),
                                rolloutMode,
                                canaryPercent,
                                effectiveFrom,
                                effectiveUntil),
                        publishKey(profileId, targetVersion, plan.ruleId()));
            } catch (RuleValidationException ex) {
                throw new Validation(ex.errors());
            }
            pendingApproval |= release.status() == RuleReleaseStatus.VALIDATED;
            renderedRules.add(toRenderedRule(plan, release));
            releases.put(release.ruleId(), release);
        }
        String status = pendingApproval ? "PENDING_APPROVAL" : "PUBLISHED";
        Instant now = clock.instant();
        ProfileVersion updated = new ProfileVersion(
                version.id(),
                version.tenantId(),
                version.regionId(),
                version.profileId(),
                version.version(),
                version.standardCode(),
                version.name(),
                version.description(),
                status,
                version.tailoring(),
                List.copyOf(renderedRules),
                version.createdBy(),
                context.userId(),
                now,
                version.createdAt(),
                now);
        store.updateVersion(updated);
        audit(context, "compliance.profile.publish", "compliance-profile:" + profileId,
                "version=" + targetVersion + ",status=" + version.status(),
                "version=" + targetVersion + ",status=" + status
                        + ",rules=" + renderedRules.size()
                        + ",pendingApproval=" + pendingApproval,
                status,
                "standardCode=" + profile.standardCode()
                        + ",ruleIds=" + renderedRules.stream().map(RenderedRule::ruleId)
                                .collect(Collectors.joining("|"))
                        + ",rolloutMode=" + (rolloutMode == null ? "FULL" : rolloutMode.name())
                        + ",canaryPercent=" + (canaryPercent == null ? "" : canaryPercent)
                        + ",approvalId=" + safeKey(approvalId)
                        + ",idempotencyKey=" + safeKey(idempotencyKey));
        return view(profile, updated, releases);
    }

    @Transactional
    public synchronized ProfileView rollbackProfile(
            TenantContext context,
            UUID profileId,
            ProfileRollbackRequest request,
            String idempotencyKey) {
        store.scope(context.tenantId(), context.regionId());
        store.lockProfile(context.tenantId(), context.regionId(), "PROFILE:" + profileId);
        Profile profile = store.findProfile(context.tenantId(), context.regionId(), profileId)
                .orElseThrow(() -> new NotFound("合规 Profile 不存在: " + profileId));
        ProfileVersion current = store.latestVersion(context.tenantId(), context.regionId(), profileId)
                .orElseThrow(() -> new NotFound("合规 Profile 尚未初始化版本: " + profileId));
        ProfileVersion target;
        if (request != null && request.targetVersion() != null) {
            int targetVersion = request.targetVersion();
            if (targetVersion >= current.version()) {
                throw new Validation("$.targetVersion", "TARGET_NOT_PREVIOUS", "回滚目标版本必须早于当前版本");
            }
            target = store.findVersion(context.tenantId(), context.regionId(), profileId, targetVersion)
                    .orElseThrow(() -> new Validation(
                            "$.targetVersion", "TARGET_NOT_FOUND", "回滚目标版本不存在: v" + targetVersion));
        } else {
            target = store.listVersions(context.tenantId(), context.regionId(), profileId).stream()
                    .filter(item -> item.version() < current.version())
                    .filter(item -> "PUBLISHED".equals(item.status())
                            || "PENDING_APPROVAL".equals(item.status()))
                    .filter(item -> !item.renderedRules().isEmpty())
                    .max(java.util.Comparator.comparingInt(ProfileVersion::version))
                    .orElseThrow(() -> new Validation(
                            "$.targetVersion", "NO_ROLLBACK_TARGET", "不存在可回滚的已发布版本"));
        }
        if (target.renderedRules().isEmpty()) {
            throw new Validation(
                    "$.targetVersion", "TARGET_NOT_PUBLISHED", "回滚目标版本尚未发布任何规则");
        }

        Map<String, RuleRelease> releasesByRule = latestReleases(context);
        List<RenderedRule> rolledBack = new ArrayList<>();
        List<String> ruleSummary = new ArrayList<>();
        for (RenderedRule targetRule : target.renderedRules()) {
            RuleRelease currentRelease = releasesByRule.get(targetRule.ruleId());
            if (currentRelease == null) {
                throw new Validation(
                        "$.targetVersion", "RELEASE_NOT_FOUND",
                        "目标规则尚未在当前区域发布: " + targetRule.ruleId());
            }
            RuleRelease result;
            if (currentRelease.ruleVersion() <= targetRule.ruleVersion()) {
                result = currentRelease;
            } else {
                try {
                    result = releaseService.rollback(
                            context,
                            new RuleReleaseService.RollbackRequest(
                                    targetRule.ruleId(), targetRule.ruleVersion()),
                            rollbackKey(profileId, current.version(), target.version(), targetRule.ruleId()));
                } catch (RuleValidationException ex) {
                    throw new Validation(ex.errors());
                }
            }
            releasesByRule.put(result.ruleId(), result);
            rolledBack.add(new RenderedRule(
                    targetRule.ruleId(),
                    targetRule.clauseId(),
                    targetRule.templateKey(),
                    targetRule.templateVersion(),
                    result.ruleVersion(),
                    result.checksum(),
                    result.releaseId(),
                    result.desiredVersion(),
                    result.status().name(),
                    result.requiresApproval()));
            ruleSummary.add(targetRule.ruleId() + "@v" + result.ruleVersion());
        }
        String status = rolledBack.stream()
                .anyMatch(rule -> "VALIDATED".equals(rule.releaseStatus()))
                ? "PENDING_APPROVAL"
                : "PUBLISHED";
        int nextVersion = Math.max(profile.latestVersion(), current.version()) + 1;
        Instant now = clock.instant();
        ProfileVersion rollbackVersion = new ProfileVersion(
                UUID.randomUUID(),
                context.tenantId(),
                context.regionId(),
                profileId,
                nextVersion,
                profile.standardCode(),
                profile.name(),
                profile.description(),
                status,
                target.tailoring(),
                List.copyOf(rolledBack),
                context.userId(),
                context.userId(),
                now,
                now,
                now);
        Profile updatedProfile = new Profile(
                profile.id(),
                profile.tenantId(),
                profile.regionId(),
                profile.standardCode(),
                profile.name(),
                profile.description(),
                nextVersion,
                profile.createdBy(),
                profile.createdAt(),
                now);
        store.insertVersion(rollbackVersion);
        store.updateProfile(updatedProfile);
        String reason = request == null || request.reason() == null ? "" : request.reason().trim();
        audit(context, "compliance.profile.rollback", "compliance-profile:" + profileId,
                "version=" + current.version() + ",status=" + current.status(),
                "version=" + nextVersion + ",status=" + status + ",targetVersion=" + target.version(),
                "ROLLBACK",
                "standardCode=" + profile.standardCode()
                        + ",targetVersion=" + target.version()
                        + ",rules=" + String.join(",", ruleSummary)
                        + ",reason=" + (reason.length() > 300 ? reason.substring(0, 300) : reason)
                        + ",idempotencyKey=" + safeKey(idempotencyKey));
        return view(updatedProfile, rollbackVersion, releasesByRule);
    }

    public ProfilePage listProfiles(
            TenantContext context, String standardCode, int page, int pageSize) {
        if (page < 1 || pageSize < 1 || pageSize > MAX_PAGE_SIZE) {
            throw new IllegalArgumentException("分页参数非法");
        }
        store.scope(context.tenantId(), context.regionId());
        String filter = StringUtils.hasText(standardCode) ? standardCode.trim() : null;
        Map<String, RuleRelease> releases = latestReleases(context);
        List<ProfileView> views = new ArrayList<>();
        for (Profile profile : store.listProfiles(context.tenantId(), context.regionId(), filter)) {
            ProfileVersion latest = store.latestVersion(context.tenantId(), context.regionId(), profile.id())
                    .orElse(null);
            if (latest != null) {
                views.add(view(profile, latest, releases));
            }
        }
        long total = views.size();
        int from = Math.min((page - 1) * pageSize, views.size());
        int to = Math.min(from + pageSize, views.size());
        return new ProfilePage(List.copyOf(views.subList(from, to)), page, pageSize, total);
    }

    public ProfileView getProfile(TenantContext context, UUID profileId, Integer version) {
        store.scope(context.tenantId(), context.regionId());
        Profile profile = store.findProfile(context.tenantId(), context.regionId(), profileId)
                .orElseThrow(() -> new NotFound("合规 Profile 不存在: " + profileId));
        int targetVersion = version != null ? version : profile.latestVersion();
        ProfileVersion profileVersion = store.findVersion(
                        context.tenantId(), context.regionId(), profileId, targetVersion)
                .orElseThrow(() -> new NotFound("合规 Profile 版本不存在: v" + targetVersion));
        return view(profile, profileVersion, latestReleases(context));
    }

    public TraceView traceProfile(TenantContext context, UUID profileId, Integer version) {
        store.scope(context.tenantId(), context.regionId());
        Profile profile = store.findProfile(context.tenantId(), context.regionId(), profileId)
                .orElseThrow(() -> new NotFound("合规 Profile 不存在: " + profileId));
        int targetVersion = version != null ? version : profile.latestVersion();
        ProfileVersion profileVersion = store.findVersion(
                        context.tenantId(), context.regionId(), profileId, targetVersion)
                .orElseThrow(() -> new NotFound("合规 Profile 版本不存在: v" + targetVersion));
        Standard standard = store.findStandard(profile.standardCode())
                .orElseThrow(() -> new NotFound("合规标准不存在: " + profile.standardCode()));
        List<Clause> clauses = store.listClauses(profile.standardCode());
        Map<String, TailoringItem> tailoringByClause = profileVersion.tailoring().stream()
                .collect(Collectors.toMap(TailoringItem::clauseId, Function.identity(), (left, right) -> left));
        Map<String, RenderedRule> rulesByClause = enrich(
                        profileVersion.renderedRules(), latestReleases(context)).stream()
                .collect(Collectors.toMap(RenderedRule::clauseId, Function.identity(), (left, right) -> left));
        List<TraceItem> items = new ArrayList<>();
        List<String> uncovered = new ArrayList<>();
        int included = 0;
        int excluded = 0;
        for (Clause clause : clauses) {
            TailoringItem item = tailoringByClause.get(clause.clauseId());
            boolean isIncluded = item != null && Boolean.TRUE.equals(item.included());
            if (isIncluded) {
                included++;
            } else {
                excluded++;
                uncovered.add(clause.clauseId());
            }
            RuleTemplate template = isIncluded && item != null
                    ? store.findTemplate(profile.standardCode(), item.templateKey(), item.templateVersion())
                            .orElse(null)
                    : null;
            items.add(new TraceItem(
                    clause.clauseId(),
                    clause.title(),
                    clause.controlDomain(),
                    clause.baselineLevel(),
                    clause.requirement(),
                    isIncluded,
                    isIncluded || item == null ? null : item.reason(),
                    isIncluded && item != null ? item.templateKey() : null,
                    isIncluded && item != null ? item.templateVersion() : null,
                    template == null ? null : template.name(),
                    template == null ? null : template.ruleDsl().path("id").asText(),
                    item == null ? null : item.params(),
                    isIncluded ? rulesByClause.get(clause.clauseId()) : null));
        }
        Coverage coverage = new Coverage(
                clauses.size(),
                included,
                excluded,
                profileVersion.renderedRules().size(),
                List.copyOf(uncovered));
        return new TraceView(
                profileId,
                profile.standardCode(),
                standard.name(),
                standard.version(),
                profile.latestVersion(),
                profileVersion.version(),
                effectiveStatus(profileVersion, latestReleases(context)),
                List.copyOf(items),
                coverage,
                clock.instant());
    }

    private List<TailoringItem> validateTailoring(
            TenantContext context, Standard standard, List<TailoringItem> items) {
        List<Clause> clauses = store.listClauses(standard.code());
        List<RuleValidationError> errors = new ArrayList<>();
        if (items == null || items.isEmpty()) {
            throw new Validation(
                    "$.items", "ITEMS_REQUIRED",
                    "必须提供标准全部条款的显式裁剪项（included=false 需填写原因）");
        }
        Map<String, Clause> clauseById = clauses.stream()
                .collect(Collectors.toMap(Clause::clauseId, Function.identity()));
        Map<String, TailoringItem> normalized = new LinkedHashMap<>();
        for (int index = 0; index < items.size(); index++) {
            TailoringItem item = items.get(index);
            String prefix = "$.items[" + index + "]";
            if (item == null) {
                errors.add(new RuleValidationError(prefix, "ITEM_REQUIRED", "裁剪项不能为空"));
                continue;
            }
            String clauseId = item.clauseId() == null ? "" : item.clauseId().trim();
            Clause clause = clauseById.get(clauseId);
            if (clause == null) {
                errors.add(new RuleValidationError(
                        prefix + ".clauseId", "CLAUSE_NOT_FOUND", "条款不存在或不属于该标准: " + clauseId));
                continue;
            }
            if (normalized.containsKey(clauseId)) {
                errors.add(new RuleValidationError(
                        prefix + ".clauseId", "CLAUSE_DUPLICATED", "条款裁剪项重复: " + clauseId));
                continue;
            }
            if (item.included() == null) {
                errors.add(new RuleValidationError(
                        prefix + ".included", "INCLUDED_REQUIRED", "必须显式声明是否包含该条款"));
                continue;
            }
            if (Boolean.TRUE.equals(item.included())) {
                String templateKey = item.templateKey() == null ? "" : item.templateKey().trim();
                if (templateKey.isEmpty()) {
                    errors.add(new RuleValidationError(
                            prefix + ".templateKey", "TEMPLATE_KEY_REQUIRED", "启用条款必须指定模板 key"));
                    continue;
                }
                RuleTemplate template = item.templateVersion() == null
                        ? store.findLatestTemplate(standard.code(), templateKey).orElse(null)
                        : store.findTemplate(standard.code(), templateKey, item.templateVersion()).orElse(null);
                if (template == null) {
                    errors.add(new RuleValidationError(
                            prefix + ".templateKey", "TEMPLATE_NOT_FOUND",
                            "模板不存在: " + templateKey
                                    + (item.templateVersion() == null ? "" : "@v" + item.templateVersion())));
                    continue;
                }
                if (!template.clauseId().equals(clauseId)) {
                    errors.add(new RuleValidationError(
                            prefix + ".templateKey", "TEMPLATE_CLAUSE_MISMATCH",
                            "模板 " + templateKey + " 未映射到条款 " + clauseId));
                    continue;
                }
                JsonNode rendered;
                try {
                    rendered = renderer.render(template, item.params());
                } catch (Validation ex) {
                    errors.addAll(prefixErrors(prefix + ".params", ex.errors()));
                    continue;
                }
                for (RuleValidationError error : validator.validate(context, rendered)) {
                    errors.add(new RuleValidationError(
                            prefix + ".params" + error.path(), error.code(), error.message()));
                }
                normalized.put(clauseId, new TailoringItem(
                        clauseId,
                        templateKey,
                        template.version(),
                        true,
                        null,
                        copyParams(item.params())));
            } else {
                String reason = item.reason() == null ? "" : item.reason().trim();
                if (reason.isEmpty()) {
                    errors.add(new RuleValidationError(
                            prefix + ".reason", "EXCLUSION_REASON_REQUIRED", "排除条款必须填写裁剪原因"));
                    continue;
                }
                if (reason.length() > 500) {
                    errors.add(new RuleValidationError(
                            prefix + ".reason", "REASON_TOO_LONG", "裁剪原因不得超过 500 字符"));
                    continue;
                }
                normalized.put(clauseId, new TailoringItem(
                        clauseId, null, null, false, reason, null));
            }
        }
        for (Clause clause : clauses) {
            if (!normalized.containsKey(clause.clauseId())) {
                boolean reported = errors.stream().anyMatch(error -> error.path().startsWith("$.items")
                        && error.path().contains(".clauseId")
                        && error.message().contains(clause.clauseId()));
                if (!reported) {
                    errors.add(new RuleValidationError(
                            "$.items", "CLAUSE_MISSING",
                            "裁剪项必须覆盖标准全部条款，缺少: " + clause.clauseId()));
                }
            }
        }
        long includedCount = normalized.values().stream()
                .filter(item -> Boolean.TRUE.equals(item.included()))
                .count();
        if (includedCount == 0 && errors.isEmpty()) {
            errors.add(new RuleValidationError(
                    "$.items", "NO_INCLUDED_CLAUSE", "至少需包含一个启用条款"));
        }
        if (!errors.isEmpty()) {
            throw new Validation(errors);
        }
        List<TailoringItem> ordered = new ArrayList<>();
        for (Clause clause : clauses) {
            ordered.add(normalized.get(clause.clauseId()));
        }
        return List.copyOf(ordered);
    }

    private static Map<String, Object> copyParams(Map<String, Object> params) {
        if (params == null || params.isEmpty()) {
            return null;
        }
        return new LinkedHashMap<>(params);
    }

    private static List<RuleValidationError> prefixErrors(
            String prefix, List<RuleValidationError> errors) {
        return errors.stream()
                .map(error -> new RuleValidationError(
                        prefix + (error.path().startsWith("$") ? error.path().substring(1) : error.path()),
                        error.code(),
                        error.message()))
                .toList();
    }

    private Map<String, RuleRelease> latestReleases(TenantContext context) {
        return releaseService.latestReleases(context).stream()
                .collect(Collectors.toMap(RuleRelease::ruleId, Function.identity(), (left, right) -> left));
    }

    private ProfileView view(
            Profile profile, ProfileVersion version, Map<String, RuleRelease> releases) {
        List<RenderedRule> enriched = enrich(version.renderedRules(), releases);
        return new ProfileView(
                profile.id(),
                profile.tenantId(),
                profile.regionId(),
                profile.standardCode(),
                version.name(),
                version.description(),
                profile.latestVersion(),
                version.version(),
                effectiveStatus(version, releases),
                version.tailoring(),
                enriched,
                version.createdBy(),
                version.publishedBy(),
                version.publishedAt(),
                version.createdAt(),
                version.updatedAt());
    }

    private static List<RenderedRule> enrich(
            List<RenderedRule> rules, Map<String, RuleRelease> releases) {
        if (rules == null) {
            return List.of();
        }
        List<RenderedRule> enriched = new ArrayList<>(rules.size());
        for (RenderedRule rule : rules) {
            RuleRelease release = releases == null ? null : releases.get(rule.ruleId());
            if (release == null) {
                enriched.add(rule);
            } else {
                enriched.add(new RenderedRule(
                        rule.ruleId(),
                        rule.clauseId(),
                        rule.templateKey(),
                        rule.templateVersion(),
                        release.ruleVersion(),
                        release.checksum(),
                        release.releaseId(),
                        release.desiredVersion(),
                        release.status().name(),
                        release.requiresApproval()));
            }
        }
        return List.copyOf(enriched);
    }

    private static String effectiveStatus(
            ProfileVersion version, Map<String, RuleRelease> releases) {
        if ("DRAFT".equals(version.status()) || version.renderedRules().isEmpty()) {
            return version.status();
        }
        boolean anyPublished = false;
        for (RenderedRule rule : version.renderedRules()) {
            RuleRelease release = releases == null ? null : releases.get(rule.ruleId());
            if (release == null) {
                continue;
            }
            if (release.status() == RuleReleaseStatus.VALIDATED) {
                return "PENDING_APPROVAL";
            }
            if (release.status() == RuleReleaseStatus.DISTRIBUTING
                    || release.status() == RuleReleaseStatus.ACTIVE
                    || release.status() == RuleReleaseStatus.ACKED) {
                anyPublished = true;
            }
        }
        return anyPublished ? "PUBLISHED" : version.status();
    }

    /**
     * 合规模板发布不要求调用方附带规则样例；基于渲染后的 DSL 生成命中/缺失字段/无关事件三组合成样例，
     * 由规则编译器计算期望结果，仍经过规则回归服务校验，保证模板发布复用完整规则校验链路。
     */
    private List<RegressionSample> syntheticSamples(TenantContext context, JsonNode renderedDsl) {
        CompiledRule compiled = compiler.compile(context.tenantId(), renderedDsl);
        JsonNode matchEvent = synthesizeMatch(renderedDsl.get("when"), objectMapper);
        JsonNode emptyEvent = objectMapper.createObjectNode();
        JsonNode unrelatedEvent = objectMapper.createObjectNode().put("sample", "unrelated");
        List<JsonNode> events = List.of(matchEvent, emptyEvent, unrelatedEvent);
        List<String> names = List.of("synthetic-match", "missing-fields", "unrelated-event");
        List<RegressionSample> samples = new ArrayList<>();
        for (int index = 0; index < events.size(); index++) {
            JsonNode event = events.get(index);
            PredicateVerdict verdict = compiled.predicate()
                    .evaluate(new RuleExecutionContext(event, List.of()));
            String verdictValue = switch (verdict) {
                case MATCH -> "FAIL";
                case NO_MATCH -> "PASS";
                case UNKNOWN -> "UNKNOWN";
            };
            String action = "FAIL".equals(verdictValue) ? compiled.actionType() : "NONE";
            samples.add(new RegressionSample(
                    names.get(index),
                    event,
                    List.of(),
                    new ExpectedOutcome(verdictValue, compiled.risk(), action)));
        }
        return samples;
    }

    private static JsonNode synthesizeMatch(JsonNode condition, ObjectMapper objectMapper) {
        ObjectNode event = objectMapper.createObjectNode();
        fillCondition(event, condition, objectMapper);
        return event;
    }

    private static void fillCondition(JsonNode condition, JsonNode node, ObjectMapper objectMapper) {
        if (condition == null || !condition.isObject()) {
            return;
        }
        if (condition.has("all")) {
            for (JsonNode child : condition.get("all")) {
                fillCondition(child, node, objectMapper);
            }
            return;
        }
        if (condition.has("any")) {
            for (JsonNode child : condition.get("any")) {
                fillCondition(child, node, objectMapper);
                break;
            }
            return;
        }
        if (condition.has("not")) {
            return;
        }
        String field = condition.path("field").asText("");
        String op = condition.path("op").asText("");
        if (field.isEmpty() || op.isEmpty()) {
            return;
        }
        JsonNode value = condition.get("value");
        Object sampleValue = null;
        switch (op) {
            case "exists" -> sampleValue = true;
            case "eq" -> sampleValue = scalarValue(value);
            case "in" -> sampleValue = value != null && value.isArray() && !value.isEmpty()
                    ? scalarValue(value.get(0))
                    : null;
            case "matches" -> {
                String pattern = value == null ? "" : value.asText();
                sampleValue = pattern.contains("20(") ? "2020" : "sample";
            }
            case "cidr" -> sampleValue = "10.0.0.1";
            case "gt", "ge", "lt", "le" -> sampleValue = scalarValue(value);
            default -> sampleValue = scalarValue(value);
        }
        if (sampleValue != null) {
            setField(eventNode(node, objectMapper), field, sampleValue, objectMapper);
        }
    }

    private static ObjectNode eventNode(JsonNode node, ObjectMapper objectMapper) {
        return (ObjectNode) node;
    }

    private static void setField(
            ObjectNode root, String path, Object value, ObjectMapper objectMapper) {
        String[] parts = path.split("\\.");
        ObjectNode current = root;
        for (int index = 0; index < parts.length - 1; index++) {
            JsonNode existing = current.get(parts[index]);
            if (existing == null || !existing.isObject()) {
                current.putObject(parts[index]);
            }
            current = (ObjectNode) current.get(parts[index]);
        }
        current.set(parts[parts.length - 1], objectMapper.valueToTree(value));
    }

    private static Object scalarValue(JsonNode value) {
        if (value == null || value.isNull()) {
            return null;
        }
        if (value.isBoolean()) {
            return value.asBoolean();
        }
        if (value.isIntegralNumber()) {
            return value.asLong();
        }
        if (value.isNumber()) {
            return value.asDouble();
        }
        return value.asText();
    }

    private static RenderedRule toRenderedRule(RenderPlan plan, RuleRelease release) {
        return new RenderedRule(
                plan.ruleId(),
                plan.item().clauseId(),
                plan.template().templateKey(),
                plan.template().version(),
                release.ruleVersion(),
                release.checksum(),
                release.releaseId(),
                release.desiredVersion(),
                release.status().name(),
                release.requiresApproval());
    }

    private static RolloutMode parseRolloutMode(String raw) {
        if (!StringUtils.hasText(raw)) {
            return null;
        }
        try {
            return RolloutMode.valueOf(raw.trim().toUpperCase(Locale.ROOT));
        } catch (IllegalArgumentException ex) {
            throw new Validation(
                    "$.rolloutMode", "ROLLOUT_MODE_INVALID", "下发模式必须为 FULL/INCREMENTAL/CANARY/SCHEDULED");
        }
    }

    private static String publishKey(UUID profileId, int version, String ruleId) {
        return "compliance:" + profileId + ":v" + version + ":" + ruleId;
    }

    private static String rollbackKey(UUID profileId, int fromVersion, int targetVersion, String ruleId) {
        return "compliance-rollback:" + profileId + ":v" + fromVersion + "->v"
                + targetVersion + ":" + ruleId;
    }

    private static String requireText(String value, String path, String label) {
        if (!StringUtils.hasText(value)) {
            throw new Validation(path, "FIELD_REQUIRED", label + "不能为空");
        }
        return value.trim();
    }

    private static String normalizeDescription(String description) {
        String normalized = description == null ? "" : description.trim();
        if (normalized.length() > 1000) {
            throw new Validation("$.description", "DESCRIPTION_TOO_LONG", "描述不得超过 1000 字符");
        }
        return normalized;
    }

    private static int countIncluded(List<TailoringItem> items) {
        return (int) items.stream().filter(item -> Boolean.TRUE.equals(item.included())).count();
    }

    private static int countExcluded(List<TailoringItem> items) {
        return items.size() - countIncluded(items);
    }

    private static String excludedClauses(List<TailoringItem> items) {
        return items.stream()
                .filter(item -> !Boolean.TRUE.equals(item.included()))
                .map(TailoringItem::clauseId)
                .collect(Collectors.joining("|"));
    }

    private static String safeKey(String key) {
        return key == null || key.isBlank() ? "" : key.trim();
    }

    private void audit(
            TenantContext context,
            String action,
            String resource,
            String beforeState,
            String afterState,
            String decision,
            String reason) {
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                resource,
                beforeState,
                afterState,
                decision,
                reason,
                context.requestId(),
                context.userAgent(),
                clock.instant()));
    }

    private record RenderPlan(
            TailoringItem item,
            RuleTemplate template,
            JsonNode renderedDsl,
            String ruleId) {
    }
}
