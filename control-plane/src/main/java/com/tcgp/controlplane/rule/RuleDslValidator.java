package com.tcgp.controlplane.rule;

import com.google.re2j.Pattern;
import com.google.re2j.PatternSyntaxException;
import com.networknt.schema.Error;
import com.networknt.schema.Schema;
import com.networknt.schema.SchemaRegistry;
import com.networknt.schema.SpecificationVersion;
import com.tcgp.controlplane.security.AccessDeniedException;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.io.IOException;
import java.io.InputStream;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Optional;
import org.springframework.stereotype.Component;
import tools.jackson.databind.JsonNode;

/**
 * 规则 DSL 校验：JSON Schema 负责语法层，语义层只补充 Schema 无法表达的检查
 * （字段字典、算子类型、名单引用、时长上下限、跨租户作用域）。
 */
@Component
public class RuleDslValidator {

    private static final String SCHEMA_LOCATION = "/contracts/rules/rule-dsl.v1.schema.json";
    private static final int MAX_DEPTH = 5;
    private static final int MAX_REGEX_LENGTH = 256;
    private static final Duration MAX_TIME_WINDOW = Duration.ofHours(24);
    private static final Duration MIN_COOLDOWN = Duration.ofMinutes(1);
    private static final java.util.regex.Pattern QUOTED_PROPERTY =
            java.util.regex.Pattern.compile("'([^']+)'");

    private final RuleListCatalog listCatalog;
    private final Schema schema;

    public RuleDslValidator(RuleListCatalog listCatalog) {
        this.listCatalog = listCatalog;
        this.schema = loadSchema();
    }

    /**
     * 完整校验。作用域租户与请求上下文不一致时抛出 403，并在全局异常处理中写审计。
     * 名单引用按请求上下文的租户/区域解析，确保与真实名单存储及规则发布范围一致。
     */
    public List<RuleValidationError> validate(TenantContext context, JsonNode rule) {
        requireSameTenant(context, rule);
        requireSameRegion(context, rule);
        if (rule == null || !rule.isObject()) {
            return List.of(new RuleValidationError(
                    "$", "SCHEMA_TYPE", "规则必须是 JSON 对象"));
        }
        List<Error> schemaErrors = schema.validate(rule);
        if (!schemaErrors.isEmpty()) {
            return schemaErrors.stream().map(RuleDslValidator::toSchemaError).toList();
        }

        List<RuleValidationError> errors = new ArrayList<>();
        validateCondition(rule.get("when"), context, 1, "$.when", errors);
        validateWindow(rule.get("window"), errors);
        return List.copyOf(errors);
    }

    private void requireSameTenant(TenantContext context, JsonNode rule) {
        if (context == null || rule == null || !rule.isObject()) {
            return;
        }
        JsonNode scope = rule.get("scope");
        if (scope == null || !scope.isObject()) {
            return;
        }
        JsonNode tenant = scope.get("tenant");
        if (tenant == null || !tenant.isTextual()) {
            return;
        }
        String declared = tenant.asText();
        if (!"*".equals(declared) && !declared.equals(context.tenantId().toString())) {
            throw new AccessDeniedException(
                    Permission.RULE_WRITE,
                    context.tenantId(),
                    context.regionId(),
                    AccessDeniedException.DATA_SCOPE_MISMATCH);
        }
    }

    private void requireSameRegion(TenantContext context, JsonNode rule) {
        if (context == null || rule == null || !rule.isObject()) {
            return;
        }
        JsonNode scope = rule.get("scope");
        JsonNode region = scope == null || !scope.isObject() ? null : scope.get("region");
        if (region == null || !region.isTextual()) {
            return;
        }
        String declared = region.asText();
        if (!"*".equals(declared) && !declared.equals(context.regionId().toString())) {
            throw new AccessDeniedException(
                    Permission.RULE_WRITE,
                    context.tenantId(),
                    context.regionId(),
                    AccessDeniedException.DATA_SCOPE_MISMATCH);
        }
    }

    private static RuleValidationError toSchemaError(Error error) {
        String path = error.getInstanceLocation() == null
                ? "$"
                : toJsonPath(error.getInstanceLocation().toString());
        String keyword = error.getKeyword() == null ? "INVALID" : error.getKeyword();
        String message = error.getMessage();
        if ("required".equals(keyword) || "additionalProperties".equals(keyword)) {
            String property = error.getProperty();
            if (property == null && message != null) {
                java.util.regex.Matcher matcher = QUOTED_PROPERTY.matcher(message);
                if (matcher.find()) {
                    property = matcher.group(1);
                }
            }
            if (property != null && !property.isBlank()) {
                path = "$".equals(path) ? "$." + property : path + "." + property;
            }
        }
        String code = "SCHEMA_" + keyword.toUpperCase(Locale.ROOT).replaceAll("[^A-Z0-9]+", "_");
        return new RuleValidationError(path, code, message);
    }

    private static String toJsonPath(String pointer) {
        if (pointer == null || pointer.isEmpty() || "/".equals(pointer)) {
            return "$";
        }
        StringBuilder path = new StringBuilder("$");
        for (String token : pointer.substring(1).split("/")) {
            String decoded = token.replace("~1", "/").replace("~0", "~");
            if (decoded.matches("[0-9]+")) {
                path.append('[').append(decoded).append(']');
            } else {
                path.append('.').append(decoded);
            }
        }
        return path.toString();
    }

    private void validateCondition(
            JsonNode condition, TenantContext context, int depth, String path, List<RuleValidationError> errors) {
        if (condition == null || !condition.isObject()) {
            return;
        }
        if (depth > MAX_DEPTH) {
            errors.add(new RuleValidationError(
                    path, "NESTING_TOO_DEEP", "条件嵌套深度不得超过 " + MAX_DEPTH + " 层"));
            return;
        }

        int variants = 0;
        variants += condition.has("all") ? 1 : 0;
        variants += condition.has("any") ? 1 : 0;
        variants += condition.has("not") ? 1 : 0;
        variants += condition.has("in_list") ? 1 : 0;
        variants += condition.has("time_window") ? 1 : 0;
        boolean predicate = condition.has("field") || condition.has("op");
        if (variants + (predicate ? 1 : 0) > 1) {
            errors.add(new RuleValidationError(
                    path, "AMBIGUOUS_CONDITION", "条件必须且只能使用一种形式"));
            return;
        }
        if (predicate) {
            if (!condition.has("field") || !condition.has("op")) {
                errors.add(new RuleValidationError(
                        path, "PREDICATE_INCOMPLETE", "字段谓词必须同时提供 field 与 op"));
                return;
            }
            validateFieldCondition(condition, path, errors);
            return;
        }
        if (variants == 0) {
            errors.add(new RuleValidationError(
                    path, "CONDITION_REQUIRED", "条件必须为 all/any/not/in_list/time_window 或字段谓词"));
            return;
        }

        if (condition.has("all") || condition.has("any")) {
            String key = condition.has("all") ? "all" : "any";
            JsonNode children = condition.get(key);
            for (int i = 0; i < children.size(); i++) {
                validateCondition(children.get(i), context, depth + 1, path + "." + key + "[" + i + "]", errors);
            }
            return;
        }
        if (condition.has("not")) {
            validateCondition(condition.get("not"), context, depth + 1, path + ".not", errors);
            return;
        }
        if (condition.has("in_list")) {
            validateInList(condition.get("in_list"), context, path + ".in_list", errors);
            return;
        }
        if (condition.has("time_window")) {
            validateTimeWindow(condition.get("time_window"), path + ".time_window", errors);
        }
    }

    private void validateFieldCondition(JsonNode condition, String path, List<RuleValidationError> errors) {
        String fieldPath = condition.get("field").asText();
        Optional<RuleField> field = RuleField.fromPath(fieldPath);
        if (field.isEmpty()) {
            errors.add(new RuleValidationError(
                    path + ".field", "UNKNOWN_FIELD", "字段不在字段字典白名单中: " + fieldPath));
            return;
        }

        String op = condition.get("op").asText();
        JsonNode value = condition.get("value");
        if ("exists".equals(op)) {
            if (value != null && !value.isBoolean()) {
                errors.add(new RuleValidationError(
                        path + ".value", "TYPE_MISMATCH", "exists 的 value 必须为布尔值"));
            }
            return;
        }
        if (value == null || value.isNull()) {
            errors.add(new RuleValidationError(
                    path + ".value", "VALUE_REQUIRED", "算子 " + op + " 必须提供 value"));
            return;
        }

        RuleField.FieldType type = field.get().type();
        switch (op) {
            case "eq", "ne" -> {
                if (type == RuleField.FieldType.DATETIME && value.isObject()) {
                    validateTimeExpression(value, path + ".value", errors);
                } else {
                    validateScalarValue(value, type, path + ".value", errors);
                }
            }
            case "gt", "ge", "lt", "le" -> {
                if (type == RuleField.FieldType.DATETIME && value.isObject()) {
                    validateTimeExpression(value, path + ".value", errors);
                } else {
                    validateOrderingValue(value, type, op, path + ".value", errors);
                }
            }
            case "in" -> validateInValue(value, type, path + ".value", errors);
            case "matches" -> validateMatchesValue(value, type, path + ".value", errors);
            case "cidr", "ip_in_range" -> validateCidrValue(value, type, op, path + ".value", errors);
            case "mac_oui" -> validateMacOuiValue(value, type, path + ".value", errors);
            default -> errors.add(new RuleValidationError(
                    path + ".op", "UNKNOWN_OPERATOR", "未知算子: " + op));
        }
    }

    private void validateTimeExpression(
            JsonNode value, String path, List<RuleValidationError> errors) {
        try {
            RuleTimeExpression.parse(value);
        } catch (IllegalArgumentException ex) {
            errors.add(new RuleValidationError(path, "INVALID_TIME_EXPRESSION", ex.getMessage()));
        }
    }

    private void validateMacOuiValue(
            JsonNode value, RuleField.FieldType type, String path, List<RuleValidationError> errors) {
        if (type != RuleField.FieldType.MAC) {
            errors.add(new RuleValidationError(
                    path, "OPERATOR_NOT_APPLICABLE", "算子 mac_oui 仅适用于 MAC 字段"));
            return;
        }
        if (!value.isTextual() || RuleMacOui.normalize(value.asText()).isEmpty()) {
            errors.add(new RuleValidationError(
                    path, "INVALID_MAC_OUI", "mac_oui 的 value 必须为 6 位十六进制 OUI"));
        }
    }

    private void validateScalarValue(
            JsonNode value, RuleField.FieldType type, String path, List<RuleValidationError> errors) {
        if (!scalarMatches(value, type)) {
            errors.add(new RuleValidationError(
                    path, "TYPE_MISMATCH", "值类型与字段类型不匹配，期望 " + type));
        }
    }

    private void validateOrderingValue(
            JsonNode value,
            RuleField.FieldType type,
            String op,
            String path,
            List<RuleValidationError> errors) {
        if (type != RuleField.FieldType.NUMBER && type != RuleField.FieldType.DATETIME) {
            errors.add(new RuleValidationError(
                    path, "OPERATOR_NOT_APPLICABLE", "算子 " + op + " 仅适用于数值或时间字段"));
            return;
        }
        if (!scalarMatches(value, type)) {
            errors.add(new RuleValidationError(
                    path, "TYPE_MISMATCH", "值类型与字段类型不匹配，期望 " + type));
            return;
        }
        if (type == RuleField.FieldType.DATETIME && !isInstant(value.asText())) {
            errors.add(new RuleValidationError(
                    path, "INVALID_DATETIME", "时间必须为 RFC3339 UTC 格式"));
        }
    }

    private void validateInValue(
            JsonNode value, RuleField.FieldType type, String path, List<RuleValidationError> errors) {
        if (type != RuleField.FieldType.STRING && type != RuleField.FieldType.NUMBER) {
            errors.add(new RuleValidationError(
                    path, "OPERATOR_NOT_APPLICABLE", "算子 in 仅适用于枚举或字符串字段"));
            return;
        }
        if (!value.isArray()) {
            errors.add(new RuleValidationError(
                    path, "TYPE_MISMATCH", "算子 in 的 value 必须为数组"));
            return;
        }
        for (int i = 0; i < value.size(); i++) {
            if (!scalarMatches(value.get(i), type)) {
                errors.add(new RuleValidationError(
                        path + "[" + i + "]", "TYPE_MISMATCH", "列表元素类型与字段类型不匹配，期望 " + type));
            }
        }
    }

    private void validateMatchesValue(
            JsonNode value, RuleField.FieldType type, String path, List<RuleValidationError> errors) {
        if (type != RuleField.FieldType.STRING && type != RuleField.FieldType.MAC) {
            errors.add(new RuleValidationError(
                    path, "OPERATOR_NOT_APPLICABLE", "算子 matches 仅适用于字符串或 MAC 字段"));
            return;
        }
        if (!value.isTextual()) {
            errors.add(new RuleValidationError(path, "TYPE_MISMATCH", "matches 的 value 必须为字符串"));
            return;
        }
        String regex = value.asText();
        if (regex.length() > MAX_REGEX_LENGTH) {
            errors.add(new RuleValidationError(
                    path, "REGEX_TOO_LONG", "正则长度不得超过 " + MAX_REGEX_LENGTH));
            return;
        }
        try {
            Pattern.compile(regex);
        } catch (PatternSyntaxException ex) {
            errors.add(new RuleValidationError(
                    path, "INVALID_REGEX", "RE2 正则无法编译: " + ex.getMessage()));
        }
    }

    private void validateCidrValue(
            JsonNode value,
            RuleField.FieldType type,
            String op,
            String path,
            List<RuleValidationError> errors) {
        if (type != RuleField.FieldType.IP) {
            errors.add(new RuleValidationError(
                    path, "OPERATOR_NOT_APPLICABLE", "算子 " + op + " 仅适用于 IP 字段"));
            return;
        }
        if (!value.isTextual() || !RuleCidr.isValid(value.asText())) {
            errors.add(new RuleValidationError(
                    path, "INVALID_CIDR", "CIDR 格式非法或前缀越界: " + value.asText()));
        }
    }

    private void validateInList(
            JsonNode inList, TenantContext context, String path, List<RuleValidationError> errors) {
        JsonNode fieldNode = inList.get("field");
        String fieldPath = fieldNode == null ? "" : fieldNode.asText();
        if (RuleField.fromPath(fieldPath).isEmpty()) {
            errors.add(new RuleValidationError(
                    path + ".field", "UNKNOWN_FIELD", "字段不在字段字典白名单中: " + fieldPath));
        }
        String listName = inList.get("list").asText();
        Optional<RuleList> list = listCatalog.find(context, listName);
        if (list.isEmpty()) {
            errors.add(new RuleValidationError(
                    path + ".list", "LIST_NOT_FOUND", "名单不存在或不属于当前租户: " + listName));
        } else if (!list.get().enabled()) {
            errors.add(new RuleValidationError(
                    path + ".list", "LIST_DISABLED", "名单未启用: " + listName));
        }
    }

    private void validateTimeWindow(JsonNode window, String path, List<RuleValidationError> errors) {
        Optional<Duration> size = RuleDurations.parse(window.get("size").asText());
        if (size.isEmpty()) {
            errors.add(new RuleValidationError(path + ".size", "INVALID_DURATION", "时间窗时长格式非法"));
        } else if (size.get().compareTo(MAX_TIME_WINDOW) > 0) {
            errors.add(new RuleValidationError(path + ".size", "DURATION_TOO_LONG", "时间窗不得超过 24 小时"));
        }
        JsonNode threshold = window.get("threshold");
        if (threshold != null && threshold.isNumber() && threshold.decimalValue().signum() <= 0) {
            errors.add(new RuleValidationError(path + ".threshold", "INVALID_THRESHOLD", "时间窗阈值必须为正数"));
        }
    }

    private void validateWindow(JsonNode window, List<RuleValidationError> errors) {
        Optional<Duration> cooldown = RuleDurations.parse(window.get("cooldown").asText());
        if (cooldown.isEmpty()) {
            errors.add(new RuleValidationError("$.window.cooldown", "INVALID_DURATION", "cooldown 格式非法"));
        } else if (cooldown.get().compareTo(MIN_COOLDOWN) < 0) {
            errors.add(new RuleValidationError("$.window.cooldown", "DURATION_TOO_SHORT", "cooldown 最小为 1m"));
        }

        JsonNode effective = window.get("effective");
        if (effective == null || !effective.isObject()) {
            return;
        }
        Instant from = parseInstant(effective.get("from").asText(), "$.window.effective.from", errors);
        Instant to = parseInstant(effective.get("to").asText(), "$.window.effective.to", errors);
        if (from != null && to != null && !from.isBefore(to)) {
            errors.add(new RuleValidationError(
                    "$.window.effective", "INVALID_TIME_RANGE", "effective.from 必须早于 effective.to"));
        }
    }

    private Instant parseInstant(String raw, String path, List<RuleValidationError> errors) {
        try {
            return Instant.parse(raw);
        } catch (RuntimeException ex) {
            errors.add(new RuleValidationError(path, "INVALID_DATETIME", "时间必须为 RFC3339 UTC 格式"));
            return null;
        }
    }

    private static boolean isInstant(String raw) {
        try {
            Instant.parse(raw);
            return true;
        } catch (RuntimeException ex) {
            return false;
        }
    }

    private static boolean scalarMatches(JsonNode value, RuleField.FieldType type) {
        if (value == null || value.isNull() || value.isArray() || value.isObject()) {
            return false;
        }
        return switch (type) {
            case STRING, MAC -> value.isTextual();
            case IP -> value.isTextual() && RuleCidr.isLiteral(value.asText());
            case DATETIME -> value.isTextual() && isInstant(value.asText());
            case NUMBER -> value.isNumber();
            case BOOLEAN -> value.isBoolean();
        };
    }

    private static Schema loadSchema() {
        try (InputStream in = RuleDslValidator.class.getResourceAsStream(SCHEMA_LOCATION)) {
            if (in == null) {
                throw new IllegalStateException("规则 DSL Schema 未在 classpath 中找到: " + SCHEMA_LOCATION);
            }
            return SchemaRegistry.withDefaultDialect(SpecificationVersion.DRAFT_2020_12).getSchema(in);
        } catch (IOException ex) {
            throw new IllegalStateException("规则 DSL Schema 加载失败: " + SCHEMA_LOCATION, ex);
        }
    }
}
