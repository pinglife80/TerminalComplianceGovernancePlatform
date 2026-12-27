package com.tcgp.controlplane.policy;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.security.AccessDeniedException;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.slo.ReleaseFreezeGuard;
import java.time.Clock;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.regex.Pattern;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

/**
 * 策略治理服务（FR-POL-01/02、系统设计 §5.6/§6.2）：
 * 策略 CRUD、区域/设备组绑定与生效窗口、优先级/冲突语义与期望状态下发（供数据面 rulesync 拉取）。
 */
@Service
public class PolicyService {

    private static final Pattern RULE_ID_PATTERN = Pattern.compile("^[A-Za-z0-9_.:-]{1,128}$");
    private static final Pattern TARGET_PATTERN = Pattern.compile("^[A-Za-z0-9_.:-]{1,128}$");
    private static final Pattern DEVICE_GROUP_PATTERN = Pattern.compile("^[A-Za-z0-9_-]{1,64}$");
    private static final Set<String> ACTION_TYPES = Set.of(
            "INHERIT", "ALLOW", "BLOCK", "QUARANTINE", "RATE_LIMIT", "PORT_ISOLATE", "VLAN_MOVE");
    private static final List<String> RISK_ORDER = List.of("LOW", "MEDIUM", "HIGH", "CRITICAL");
    private static final Set<String> STATUSES = Set.of("ACTIVE", "DISABLED");
    private static final Set<String> ROLLOUT_MODES = Set.of("FULL", "INCREMENTAL", "CANARY", "SCHEDULED");
    private static final int MAX_RULE_MATCHES = 64;

    private final PolicyStore store;
    private final AuditSink auditSink;
    private final Clock clock;
    private ReleaseFreezeGuard releaseFreezeGuard;

    public PolicyService(PolicyStore store, AuditSink auditSink, Clock clock) {
        this.store = store;
        this.auditSink = auditSink;
        this.clock = clock;
    }

    @Autowired(required = false)
    public void setReleaseFreezeGuard(ReleaseFreezeGuard releaseFreezeGuard) {
        this.releaseFreezeGuard = releaseFreezeGuard;
    }

    private void ensureNotFrozen(TenantContext context, String action) {
        if (releaseFreezeGuard != null) {
            releaseFreezeGuard.ensureReleaseAllowed(context, action);
        }
    }

    public PolicyPage list(TenantContext context, int page, int pageSize, String status) {
        String normalizedStatus = normalizeStatusFilter(status);
        long total = store.countByRegion(context.tenantId(), context.regionId(), normalizedStatus);
        long offset = (long) (page - 1) * pageSize;
        List<Policy> items = store.listByRegion(
                        context.tenantId(), context.regionId(), normalizedStatus, offset, pageSize)
                .stream()
                .map(policy -> forRegion(policy, context.regionId()))
                .toList();
        return new PolicyPage(items, page, pageSize, total);
    }

    public Policy get(TenantContext context, String policyId) {
        Policy policy = load(context.tenantId(), policyId);
        requireBound(policy, context.regionId());
        return forRegion(policy, context.regionId());
    }

    public Policy create(TenantContext context, PolicyCreateRequest request) {
        ensureNotFrozen(context, "policy.create");
        PolicySpec spec = validate(
                request == null ? null : request.name(),
                request == null ? null : request.description(),
                request == null ? null : request.priority(),
                request == null ? null : request.actionType(),
                request == null ? null : request.actionTarget(),
                request == null ? null : request.requireApproval(),
                request == null ? null : request.matchRuleIds(),
                request == null ? null : request.matchRiskLevels(),
                request == null ? null : request.status(),
                "ACTIVE");
        List<PolicyBinding> bindings = validateBindings(
                context, request == null ? null : request.bindings());
        Rollout rollout = normalizeRollout(
                request == null ? null : request.rolloutMode(),
                request == null ? null : request.canaryPercent(),
                "FULL", null, false);
        validateScheduledBindings(rollout.mode(), bindings);
        Instant now = clock.instant();
        Policy policy = new Policy(
                UUID.randomUUID(),
                context.tenantId(),
                spec.name(),
                spec.description(),
                spec.priority(),
                spec.actionType(),
                spec.actionTarget(),
                spec.requireApproval(),
                spec.matchRuleIds(),
                spec.matchRiskLevels(),
                spec.status(),
                bindings,
                context.userId(),
                context.userId(),
                now,
                now,
                1,
                rollout.mode(),
                rollout.canaryPercent());
        store.save(policy);
        audit(context, "policy.create", policy, null, "created");
        return forRegion(policy, context.regionId());
    }

    public Policy update(TenantContext context, String policyId, PolicyUpdateRequest request) {
        ensureNotFrozen(context, "policy.update");
        Policy existing = load(context.tenantId(), policyId);
        requireBound(existing, context.regionId());
        PolicySpec spec = validate(
                request == null ? null : request.name(),
                request == null ? null : request.description(),
                request == null ? null : request.priority(),
                request == null ? null : request.actionType(),
                request == null ? null : request.actionTarget(),
                request == null ? null : request.requireApproval(),
                request == null ? null : request.matchRuleIds(),
                request == null ? null : request.matchRiskLevels(),
                request == null ? null : request.status(),
                existing.status());
        Rollout rollout = normalizeRollout(
                request == null ? null : request.rolloutMode(),
                request == null ? null : request.canaryPercent(),
                existing.rolloutMode(), existing.canaryPercent(), true);
        validateScheduledBindings(rollout.mode(), existing.bindings());
        Instant now = clock.instant();
        Policy updated = new Policy(
                existing.policyId(),
                existing.tenantId(),
                spec.name(),
                spec.description(),
                spec.priority(),
                spec.actionType(),
                spec.actionTarget(),
                spec.requireApproval(),
                spec.matchRuleIds(),
                spec.matchRiskLevels(),
                spec.status(),
                existing.bindings(),
                existing.createdBy(),
                context.userId(),
                existing.createdAt(),
                now,
                existing.version() + 1,
                rollout.mode(),
                rollout.canaryPercent());
        store.save(updated);
        audit(context, "policy.update", updated, summary(existing), "updated");
        return forRegion(updated, context.regionId());
    }

    public Policy addBinding(
            TenantContext context, String policyId, PolicyBindingRequest request) {
        ensureNotFrozen(context, "policy.binding");
        Policy existing = load(context.tenantId(), policyId);
        requireBound(existing, context.regionId());
        PolicyBinding binding = validateBinding(context, request);
        Map<String, PolicyBinding> merged = new LinkedHashMap<>();
        for (PolicyBinding current : existing.bindings()) {
            merged.put(bindingKey(current), current);
        }
        merged.put(bindingKey(binding), binding);
        List<PolicyBinding> bindings = merged.values().stream()
                .sorted(Comparator.comparing(PolicyBinding::regionId)
                        .thenComparing(PolicyBinding::deviceGroup))
                .toList();
        validateScheduledBindings(existing.rolloutMode(), bindings);
        Instant now = clock.instant();
        Policy updated = new Policy(
                existing.policyId(),
                existing.tenantId(),
                existing.name(),
                existing.description(),
                existing.priority(),
                existing.actionType(),
                existing.actionTarget(),
                existing.requireApproval(),
                existing.matchRuleIds(),
                existing.matchRiskLevels(),
                existing.status(),
                bindings,
                existing.createdBy(),
                context.userId(),
                existing.createdAt(),
                now,
                existing.version() + 1,
                existing.rolloutMode(),
                existing.canaryPercent());
        store.save(updated);
        audit(context, "policy.binding.add", updated, summary(existing), "binding=" + describeBinding(binding));
        return forRegion(updated, context.regionId());
    }

    /** 生成当前区域可下发的 ACTIVE 策略期望项（每个绑定展开为一条，含设备组与生效窗口）。 */
    public List<DesiredPolicy> desiredPolicies(UUID tenantId, UUID regionId) {
        List<DesiredPolicy> desired = new ArrayList<>();
        for (Policy policy : store.listActiveByRegion(tenantId, regionId)) {
            for (PolicyBinding binding : policy.bindings()) {
                if (!binding.regionId().equals(regionId)) {
                    continue;
                }
                desired.add(new DesiredPolicy(
                        policy.policyId(),
                        policy.name(),
                        policy.priority(),
                        policy.matchRuleIds(),
                        policy.matchRiskLevels(),
                        policy.actionType(),
                        policy.actionTarget(),
                        policy.requireApproval(),
                        binding.deviceGroup(),
                        binding.effectiveFrom(),
                        binding.effectiveUntil(),
                        policy.version(),
                        policy.updatedAt(),
                        policy.rolloutMode(),
                        policy.canaryPercent()));
            }
        }
        desired.sort(Comparator.comparingInt(DesiredPolicy::priority)
                .thenComparing(policy -> policy.policyId().toString())
                .thenComparing(DesiredPolicy::deviceGroup));
        return desired;
    }

    private Policy load(UUID tenantId, String policyId) {
        UUID id = parsePolicyId(policyId);
        return store.findById(tenantId, id)
                .orElseThrow(() -> new PolicyNotFoundException("策略不存在"));
    }

    private static void requireBound(Policy policy, UUID regionId) {
        if (!policy.boundToRegion(regionId)) {
            throw new PolicyNotFoundException("策略不存在");
        }
    }

    private Policy forRegion(Policy policy, UUID regionId) {
        List<PolicyBinding> bindings = policy.bindings().stream()
                .filter(binding -> binding.regionId().equals(regionId))
                .sorted(Comparator.comparing(PolicyBinding::deviceGroup))
                .toList();
        return new Policy(
                policy.policyId(),
                policy.tenantId(),
                policy.name(),
                policy.description(),
                policy.priority(),
                policy.actionType(),
                policy.actionTarget(),
                policy.requireApproval(),
                policy.matchRuleIds(),
                policy.matchRiskLevels(),
                policy.status(),
                bindings,
                policy.createdBy(),
                policy.updatedBy(),
                policy.createdAt(),
                policy.updatedAt(),
                policy.version(),
                policy.rolloutMode(),
                policy.canaryPercent());
    }

    /** 策略版本历史（最新在前）；历史策略无快照时返回当前版本快照。 */
    public List<PolicyVersion> versions(TenantContext context, String policyId) {
        Policy policy = load(context.tenantId(), policyId);
        requireBound(policy, context.regionId());
        List<PolicyVersion> versions = store.listVersions(context.tenantId(), policy.policyId());
        if (versions == null || versions.isEmpty()) {
            return List.of(new PolicyVersion(
                    policy.policyId(), policy.tenantId(), policy.version(), policy.name(),
                    policy.description(), policy.priority(), policy.actionType(), policy.actionTarget(),
                    policy.requireApproval(), policy.matchRuleIds(), policy.matchRiskLevels(),
                    policy.status(), policy.rolloutMode(), policy.canaryPercent(), policy.bindings(),
                    policy.updatedBy(), policy.updatedAt()));
        }
        return versions;
    }

    /** 回滚到指定历史版本：生成新版本号并保留完整版本链，写 policy.rollback 审计。 */
    public Policy rollback(TenantContext context, String policyId, PolicyRollbackRequest request) {
        ensureNotFrozen(context, "policy.rollback");
        Policy existing = load(context.tenantId(), policyId);
        requireBound(existing, context.regionId());
        if (request == null || request.version() == null || request.version() < 1) {
            throw new IllegalArgumentException("version 必须为正整数");
        }
        String note = request.note() == null ? "" : request.note().trim();
        if (note.length() > 500) {
            throw new IllegalArgumentException("note 不能超过 500 字符");
        }
        PolicyVersion target = store.findVersion(context.tenantId(), existing.policyId(), request.version());
        if (target == null) {
            throw new IllegalArgumentException("策略版本不存在: " + request.version());
        }
        Policy snapshot = target.toPolicy();
        requireBound(snapshot, context.regionId());
        validateScheduledBindings(snapshot.rolloutMode(), snapshot.bindings());
        Instant now = clock.instant();
        Policy rolledBack = new Policy(
                existing.policyId(),
                existing.tenantId(),
                snapshot.name(),
                snapshot.description(),
                snapshot.priority(),
                snapshot.actionType(),
                snapshot.actionTarget(),
                snapshot.requireApproval(),
                snapshot.matchRuleIds(),
                snapshot.matchRiskLevels(),
                snapshot.status(),
                snapshot.bindings(),
                existing.createdBy(),
                context.userId(),
                existing.createdAt(),
                now,
                existing.version() + 1,
                snapshot.rolloutMode(),
                snapshot.canaryPercent());
        store.save(rolledBack);
        audit(context, "policy.rollback", rolledBack, summary(existing),
                "version=" + request.version() + (note.isEmpty() ? "" : ";note=" + note));
        return forRegion(rolledBack, context.regionId());
    }

    /** 区域数据面上报实际生效策略版本（内部接口），写 policy.ack 审计。 */
    public int ack(TenantContext context, PolicyAckRequest request) {
        if (request == null || request.items() == null || request.items().isEmpty()) {
            throw new IllegalArgumentException("items 不能为空");
        }
        if (request.items().size() > 200) {
            throw new IllegalArgumentException("items 不能超过 200 项");
        }
        Instant now = clock.instant();
        int accepted = 0;
        for (PolicyAckRequest.Item item : request.items()) {
            if (item == null || item.policyId() == null || item.version() == null || item.version() < 1) {
                throw new IllegalArgumentException("ack 项必须包含 policyId 与正数 version");
            }
            Policy policy = load(context.tenantId(), item.policyId().toString());
            requireBound(policy, context.regionId());
            String deviceGroup = normalizeDeviceGroup(item.deviceGroup());
            store.saveRegionState(new PolicyRegionState(
                    context.tenantId(), context.regionId(), policy.policyId(),
                    deviceGroup, item.version(), now));
            accepted++;
        }
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                "policy.ack",
                "policy:region-state",
                null,
                "items=" + accepted,
                "ALLOW",
                "region=" + context.regionId(),
                context.requestId(),
                context.userAgent(),
                now));
        return accepted;
    }

    /** 策略期望版本与区域实际版本对账。 */
    public List<PolicyDiff> diff(TenantContext context) {
        Map<String, PolicyRegionState> actual = new LinkedHashMap<>();
        for (PolicyRegionState state : store.listRegionStates(context.tenantId(), context.regionId())) {
            actual.put(state.policyId() + "|" + state.deviceGroup(), state);
        }
        List<PolicyDiff> diffs = new ArrayList<>();
        for (Policy policy : store.listActiveByRegion(context.tenantId(), context.regionId())) {
            for (PolicyBinding binding : policy.bindings()) {
                if (!binding.regionId().equals(context.regionId())) {
                    continue;
                }
                PolicyRegionState state = actual.get(policy.policyId() + "|" + binding.deviceGroup());
                Integer actualVersion = state == null ? null : state.version();
                diffs.add(new PolicyDiff(
                        policy.policyId(),
                        policy.name(),
                        binding.deviceGroup(),
                        policy.version(),
                        actualVersion,
                        actualVersion != null && actualVersion == policy.version(),
                        policy.status(),
                        policy.updatedAt()));
            }
        }
        diffs.sort(Comparator.comparing(PolicyDiff::policyId)
                .thenComparing(PolicyDiff::deviceGroup));
        return List.copyOf(diffs);
    }

    private List<PolicyBinding> validateBindings(
            TenantContext context, List<PolicyBindingRequest> raw) {
        if (raw == null || raw.isEmpty()) {
            return List.of(new PolicyBinding(context.regionId(), "*", null, null));
        }
        Map<String, PolicyBinding> bindings = new LinkedHashMap<>();
        for (PolicyBindingRequest request : raw) {
            if (request == null) {
                throw new IllegalArgumentException("bindings 不能包含空项");
            }
            PolicyBinding binding = validateBinding(context, request);
            String key = bindingKey(binding);
            if (bindings.putIfAbsent(key, binding) != null) {
                throw new IllegalArgumentException("bindings 不能重复绑定同一区域与设备组");
            }
        }
        return bindings.values().stream()
                .sorted(Comparator.comparing(PolicyBinding::regionId)
                        .thenComparing(PolicyBinding::deviceGroup))
                .toList();
    }

    private PolicyBinding validateBinding(
            TenantContext context, PolicyBindingRequest request) {
        if (request == null) {
            throw new IllegalArgumentException("绑定请求不能为空");
        }
        UUID regionId = context.regionId();
        if (StringUtils.hasText(request.regionId())) {
            UUID requested;
            try {
                requested = UUID.fromString(request.regionId().trim());
            } catch (IllegalArgumentException ex) {
                throw new IllegalArgumentException("regionId 必须为 UUID");
            }
            if (!requested.equals(context.regionId())) {
                throw new AccessDeniedException(
                        Permission.POLICY_WRITE,
                        context.tenantId(),
                        requested,
                        AccessDeniedException.DATA_SCOPE_MISMATCH);
            }
            regionId = requested;
        }
        String deviceGroup = normalizeDeviceGroup(request.deviceGroup());
        Instant from = request.effectiveFrom();
        Instant until = request.effectiveUntil();
        if (from != null && until != null && !until.isAfter(from)) {
            throw new IllegalArgumentException("effectiveUntil 必须晚于 effectiveFrom");
        }
        return new PolicyBinding(regionId, deviceGroup, from, until);
    }

    private static String normalizeDeviceGroup(String raw) {
        if (!StringUtils.hasText(raw)) {
            return "*";
        }
        String normalized = raw.trim();
        if ("*".equals(normalized)) {
            return "*";
        }
        if (!DEVICE_GROUP_PATTERN.matcher(normalized).matches()) {
            throw new IllegalArgumentException("deviceGroup 仅允许字母、数字、下划线、连字符（1-64 字符）或 *");
        }
        return normalized;
    }

    private static String normalizeStatusFilter(String raw) {
        if (!StringUtils.hasText(raw)) {
            return null;
        }
        String normalized = raw.trim().toUpperCase(Locale.ROOT);
        if (!STATUSES.contains(normalized)) {
            throw new IllegalArgumentException("status 必须为 ACTIVE 或 DISABLED");
        }
        return normalized;
    }

    private PolicySpec validate(
            String rawName,
            String rawDescription,
            Integer rawPriority,
            String rawActionType,
            String rawActionTarget,
            Boolean requireApproval,
            List<String> rawRuleIds,
            List<String> rawRiskLevels,
            String rawStatus,
            String defaultStatus) {
        String name = validateText(rawName, "name", 1, 128, false);
        String description = validateText(rawDescription, "description", 0, 512, true);
        if (rawPriority == null || rawPriority < 1 || rawPriority > 1000) {
            throw new IllegalArgumentException("priority 必须为 1-1000 的整数");
        }
        String actionType = StringUtils.hasText(rawActionType)
                ? rawActionType.trim().toUpperCase(Locale.ROOT)
                : "";
        if (!ACTION_TYPES.contains(actionType)) {
            throw new IllegalArgumentException(
                    "actionType 必须为 INHERIT、ALLOW、BLOCK、QUARANTINE、RATE_LIMIT、PORT_ISOLATE 或 VLAN_MOVE");
        }
        String actionTarget = rawActionTarget == null ? "" : rawActionTarget.trim();
        if (!actionTarget.isEmpty() && !TARGET_PATTERN.matcher(actionTarget).matches()) {
            throw new IllegalArgumentException("actionTarget 仅允许字母、数字与 _ . : -（1-128 字符）");
        }
        if (("INHERIT".equals(actionType) || "ALLOW".equals(actionType)) && !actionTarget.isEmpty()) {
            throw new IllegalArgumentException("INHERIT/ALLOW 策略不得设置 actionTarget");
        }
        Boolean approval = requireApproval;
        if ("ALLOW".equals(actionType)) {
            if (Boolean.TRUE.equals(approval)) {
                throw new IllegalArgumentException("ALLOW 策略不得要求审批");
            }
            approval = Boolean.FALSE;
        }
        List<String> ruleIds = normalizeRuleIds(rawRuleIds);
        List<String> riskLevels = normalizeRiskLevels(rawRiskLevels);
        String status = StringUtils.hasText(rawStatus)
                ? rawStatus.trim().toUpperCase(Locale.ROOT)
                : defaultStatus;
        if (!STATUSES.contains(status)) {
            throw new IllegalArgumentException("status 必须为 ACTIVE 或 DISABLED");
        }
        return new PolicySpec(
                name, description, rawPriority, actionType, actionTarget, approval,
                ruleIds, riskLevels, status);
    }

    private static String validateText(
            String raw, String field, int minLength, int maxLength, boolean allowEmpty) {
        if (raw == null) {
            if (allowEmpty) {
                return "";
            }
            throw new IllegalArgumentException(field + " 必填");
        }
        String value = raw.trim();
        if (value.length() < minLength || value.length() > maxLength) {
            throw new IllegalArgumentException(
                    field + " 长度必须在 " + Math.max(minLength, 1) + " 到 " + maxLength + " 之间");
        }
        for (int index = 0; index < value.length(); index += 1) {
            char ch = value.charAt(index);
            if (ch < 0x20 || ch == 0x7f) {
                throw new IllegalArgumentException(field + " 不得包含控制字符");
            }
        }
        return value;
    }

    private static List<String> normalizeRuleIds(List<String> raw) {
        if (raw == null || raw.isEmpty()) {
            return List.of();
        }
        if (raw.size() > MAX_RULE_MATCHES) {
            throw new IllegalArgumentException("matchRuleIds 最多 64 项");
        }
        Set<String> values = new LinkedHashSet<>();
        for (String item : raw) {
            if (item == null || item.isBlank()) {
                throw new IllegalArgumentException("matchRuleIds 不能包含空项");
            }
            String ruleId = item.trim();
            if (!RULE_ID_PATTERN.matcher(ruleId).matches()) {
                throw new IllegalArgumentException("matchRuleIds 含非法规则 ID: " + ruleId);
            }
            values.add(ruleId);
        }
        return List.copyOf(values);
    }

    private static List<String> normalizeRiskLevels(List<String> raw) {
        if (raw == null || raw.isEmpty()) {
            return List.of();
        }
        Set<String> values = new LinkedHashSet<>();
        for (String item : raw) {
            if (item == null || item.isBlank()) {
                throw new IllegalArgumentException("matchRiskLevels 不能包含空项");
            }
            String level = item.trim().toUpperCase(Locale.ROOT);
            if (!RISK_ORDER.contains(level)) {
                throw new IllegalArgumentException("matchRiskLevels 含非法风险级别: " + item);
            }
            values.add(level);
        }
        return RISK_ORDER.stream().filter(values::contains).toList();
    }

    private static UUID parsePolicyId(String raw) {
        if (!StringUtils.hasText(raw) || raw.length() > 64) {
            throw new IllegalArgumentException("policyId 必须为 UUID");
        }
        try {
            return UUID.fromString(raw.trim());
        } catch (IllegalArgumentException ex) {
            throw new IllegalArgumentException("policyId 必须为 UUID");
        }
    }

    private static String bindingKey(PolicyBinding binding) {
        return binding.regionId() + "|" + binding.deviceGroup();
    }

    private static String describeBinding(PolicyBinding binding) {
        return "region=" + binding.regionId()
                + ",deviceGroup=" + binding.deviceGroup()
                + ",effectiveFrom=" + (binding.effectiveFrom() == null ? "" : binding.effectiveFrom())
                + ",effectiveUntil=" + (binding.effectiveUntil() == null ? "" : binding.effectiveUntil());
    }

    private void audit(
            TenantContext context, String action, Policy policy, String before, String reason) {
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                "policy:" + policy.policyId(),
                before,
                summary(policy),
                "ALLOW",
                reason,
                context.requestId(),
                context.userAgent(),
                clock.instant()));
    }

    private static String summary(Policy policy) {
        return "name=" + policy.name()
                + ";priority=" + policy.priority()
                + ";actionType=" + policy.actionType()
                + ";actionTarget=" + policy.actionTarget()
                + ";requireApproval=" + policy.requireApproval()
                + ";matchRuleIds=" + policy.matchRuleIds()
                + ";matchRiskLevels=" + policy.matchRiskLevels()
                + ";status=" + policy.status()
                + ";version=" + policy.version()
                + ";rolloutMode=" + policy.rolloutMode()
                + ";canaryPercent=" + policy.canaryPercent()
                + ";bindings=" + policy.bindings().size();
    }

    private static Rollout normalizeRollout(
            String rawMode,
            Integer rawPercent,
            String existingMode,
            Integer existingPercent,
            boolean preserveWhenAbsent) {
        if (preserveWhenAbsent && rawMode == null && rawPercent == null) {
            return new Rollout(
                    existingMode == null || existingMode.isBlank() ? "FULL" : existingMode,
                    existingPercent);
        }
        String mode = rawMode == null || rawMode.isBlank()
                ? (existingMode == null || existingMode.isBlank() ? "FULL" : existingMode)
                : rawMode.trim().toUpperCase(Locale.ROOT);
        if (!ROLLOUT_MODES.contains(mode)) {
            throw new IllegalArgumentException("rolloutMode 必须为 FULL、INCREMENTAL、CANARY 或 SCHEDULED");
        }
        Integer percent = rawPercent;
        boolean canaryMode = "CANARY".equals(mode) || "INCREMENTAL".equals(mode);
        if (canaryMode) {
            if (percent == null) {
                throw new IllegalArgumentException("CANARY/INCREMENTAL 模式必须提供 1-100 的 canaryPercent");
            }
            if (percent < 1 || percent > 100) {
                throw new IllegalArgumentException("canaryPercent 必须在 1 到 100 之间");
            }
        } else if (percent != null) {
            throw new IllegalArgumentException("canaryPercent 仅适用于 CANARY 或 INCREMENTAL 模式");
        }
        return new Rollout(mode, percent);
    }

    private static void validateScheduledBindings(String mode, List<PolicyBinding> bindings) {
        if (!"SCHEDULED".equals(mode)) {
            return;
        }
        for (PolicyBinding binding : bindings) {
            if (binding.effectiveFrom() == null) {
                throw new IllegalArgumentException("SCHEDULED 策略的绑定必须设置 effectiveFrom");
            }
        }
    }

    private record Rollout(String mode, Integer canaryPercent) {}

    private record PolicySpec(
            String name,
            String description,
            int priority,
            String actionType,
            String actionTarget,
            Boolean requireApproval,
            List<String> matchRuleIds,
            List<String> matchRiskLevels,
            String status) {}
}
