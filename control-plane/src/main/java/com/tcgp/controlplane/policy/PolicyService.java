package com.tcgp.controlplane.policy;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.security.AccessDeniedException;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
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
    private static final int MAX_RULE_MATCHES = 64;

    private final PolicyStore store;
    private final AuditSink auditSink;
    private final Clock clock;

    public PolicyService(PolicyStore store, AuditSink auditSink, Clock clock) {
        this.store = store;
        this.auditSink = auditSink;
        this.clock = clock;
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
                1);
        store.save(policy);
        audit(context, "policy.create", policy, null, "created");
        return forRegion(policy, context.regionId());
    }

    public Policy update(TenantContext context, String policyId, PolicyUpdateRequest request) {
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
                existing.version() + 1);
        store.save(updated);
        audit(context, "policy.update", updated, summary(existing), "updated");
        return forRegion(updated, context.regionId());
    }

    public Policy addBinding(
            TenantContext context, String policyId, PolicyBindingRequest request) {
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
                existing.version() + 1);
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
                        policy.updatedAt()));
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
                policy.version());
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
                + ";bindings=" + policy.bindings().size();
    }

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
