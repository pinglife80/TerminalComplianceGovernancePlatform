package com.tcgp.controlplane.rule;

import com.google.re2j.Pattern;
import java.math.BigDecimal;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import org.springframework.stereotype.Component;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ArrayNode;
import tools.jackson.databind.node.ObjectNode;

/**
 * 将已通过校验的 DSL 编译为可执行条件树，并计算规范化 checksum。
 */
@Component
public class RuleCompiler {

    private final ObjectMapper objectMapper;
    private final RuleListCatalog listCatalog;

    public RuleCompiler(ObjectMapper objectMapper, RuleListCatalog listCatalog) {
        this.objectMapper = objectMapper;
        this.listCatalog = listCatalog;
    }

    public CompiledRule compile(UUID tenantId, JsonNode rule) {
        JsonNode action = rule.get("action");
        JsonNode window = rule.get("window");
        String risk = rule.get("risk").asText();

        RulePredicate predicate = compileCondition(tenantId, rule.get("when"));
        Duration cooldown = RuleDurations.parse(window.get("cooldown").asText())
                .orElseThrow(() -> new IllegalStateException("cooldown 非法: " + window.get("cooldown")));

        Instant effectiveFrom = null;
        Instant effectiveTo = null;
        JsonNode effective = window.get("effective");
        if (effective != null && effective.isObject()) {
            effectiveFrom = Instant.parse(effective.get("from").asText());
            effectiveTo = Instant.parse(effective.get("to").asText());
        }

        JsonNode approval = action.get("requireApproval");
        boolean requireApproval = approval != null && approval.isBoolean()
                ? approval.asBoolean()
                : "HIGH".equals(risk) || "CRITICAL".equals(risk);

        JsonNode target = action.get("target");
        return new CompiledRule(
                rule.get("id").asText(),
                rule.get("version").asInt(),
                checksum(rule),
                risk,
                action.get("type").asText(),
                target == null || target.isNull() ? null : target.asText(),
                requireApproval,
                cooldown,
                effectiveFrom,
                effectiveTo,
                predicate);
    }

    private RulePredicate compileCondition(UUID tenantId, JsonNode condition) {
        if (condition.has("all")) {
            List<RulePredicate> children = compileChildren(tenantId, condition.get("all"));
            return context -> combineAll(children, context);
        }
        if (condition.has("any")) {
            List<RulePredicate> children = compileChildren(tenantId, condition.get("any"));
            return context -> combineAny(children, context);
        }
        if (condition.has("not")) {
            RulePredicate child = compileCondition(tenantId, condition.get("not"));
            return context -> negate(child.evaluate(context));
        }
        if (condition.has("in_list")) {
            return compileInList(tenantId, condition.get("in_list"));
        }
        if (condition.has("time_window")) {
            return compileTimeWindow(condition.get("time_window"));
        }
        return compileFieldCondition(condition);
    }

    private List<RulePredicate> compileChildren(UUID tenantId, JsonNode children) {
        List<RulePredicate> compiled = new ArrayList<>(children.size());
        for (JsonNode child : children.values()) {
            compiled.add(compileCondition(tenantId, child));
        }
        return List.copyOf(compiled);
    }

    private RulePredicate compileInList(UUID tenantId, JsonNode inList) {
        String listName = inList.get("list").asText();
        String field = inList.get("field").asText();
        Set<String> entries = listCatalog.find(tenantId, listName)
                .filter(RuleList::enabled)
                .map(RuleList::entries)
                .orElseThrow(() -> new IllegalStateException("名单不存在、未启用或跨租户: " + listName));
        Set<String> snapshot = Set.copyOf(entries);
        return context -> {
            JsonNode actual = fieldValue(context.event(), field);
            if (actual == null || actual.isNull()) {
                return PredicateVerdict.UNKNOWN;
            }
            return snapshot.contains(actual.asText()) ? PredicateVerdict.MATCH : PredicateVerdict.NO_MATCH;
        };
    }

    private RulePredicate compileTimeWindow(JsonNode timeWindow) {
        Duration size = RuleDurations.parse(timeWindow.get("size").asText())
                .orElseThrow(() -> new IllegalStateException("time_window.size 非法"));
        String agg = timeWindow.get("agg").asText();
        return context -> evaluateTimeWindow(context, size, agg);
    }

    private RulePredicate compileFieldCondition(JsonNode condition) {
        String field = condition.get("field").asText();
        String op = condition.get("op").asText();
        RuleField.FieldType type = RuleField.fromPath(field)
                .orElseThrow(() -> new IllegalStateException("字段未注册: " + field))
                .type();
        JsonNode expected = condition.get("value") == null ? null : condition.get("value").deepCopy();

        Set<String> enumerated = null;
        if ("in".equals(op)) {
            enumerated = new LinkedHashSet<>();
            for (JsonNode item : expected.values()) {
                enumerated.add(item.asText());
            }
        }
        Pattern regex = "matches".equals(op) ? Pattern.compile(expected.asText()) : null;
        String cidr = ("cidr".equals(op) || "ip_in_range".equals(op)) ? expected.asText() : null;
        String macOui = "mac_oui".equals(op)
                ? RuleMacOui.normalize(expected.asText())
                        .orElseThrow(() -> new IllegalStateException("mac_oui 非法: " + expected.asText()))
                : null;
        RuleTimeExpression timeExpression =
                type == RuleField.FieldType.DATETIME
                                && expected != null
                                && expected.isObject()
                                && Set.of("eq", "ne", "gt", "ge", "lt", "le").contains(op)
                        ? RuleTimeExpression.parse(expected)
                        : null;

        Set<String> inValues = enumerated;
        return context -> {
            JsonNode actual = fieldValue(context.event(), field);
            if ("exists".equals(op)) {
                boolean present = actual != null
                        && !actual.isNull()
                        && !(actual.isTextual() && actual.asText().isEmpty())
                        && !(actual.isArray() && actual.isEmpty())
                        && !(actual.isObject() && actual.isEmpty());
                return present ? PredicateVerdict.MATCH : PredicateVerdict.NO_MATCH;
            }
            if (actual == null || actual.isNull()) {
                return PredicateVerdict.UNKNOWN;
            }
            if (timeExpression != null) {
                return compareTimeExpression(actual, op, timeExpression, context);
            }
            return switch (op) {
                case "eq" -> scalarEquals(actual, expected, type)
                        ? PredicateVerdict.MATCH
                        : PredicateVerdict.NO_MATCH;
                case "ne" -> scalarEquals(actual, expected, type)
                        ? PredicateVerdict.NO_MATCH
                        : PredicateVerdict.MATCH;
                case "gt", "ge", "lt", "le" -> compareOrdered(actual, expected, type, op);
                case "in" -> inValues.contains(actual.asText())
                        ? PredicateVerdict.MATCH
                        : PredicateVerdict.NO_MATCH;
                case "matches" -> regex.matcher(actual.asText()).matches()
                        ? PredicateVerdict.MATCH
                        : PredicateVerdict.NO_MATCH;
                case "cidr", "ip_in_range" -> RuleCidr.contains(actual.asText(), cidr)
                        ? PredicateVerdict.MATCH
                        : PredicateVerdict.NO_MATCH;
                case "mac_oui" -> RuleMacOui.matches(actual.asText(), macOui)
                        ? PredicateVerdict.MATCH
                        : PredicateVerdict.NO_MATCH;
                default -> PredicateVerdict.UNKNOWN;
            };
        };
    }

    private static PredicateVerdict compareTimeExpression(
            JsonNode actual, String op, RuleTimeExpression expression, RuleExecutionContext context) {
        if (!actual.isTextual()) {
            return PredicateVerdict.UNKNOWN;
        }
        Instant actualInstant;
        try {
            actualInstant = Instant.parse(actual.asText());
        } catch (RuntimeException ex) {
            return PredicateVerdict.UNKNOWN;
        }
        Instant reference = eventReference(context);
        Instant expected = expression.resolve(reference);
        int comparison = actualInstant.compareTo(expected);
        boolean matched = switch (op) {
            case "eq" -> comparison == 0;
            case "ne" -> comparison != 0;
            case "gt" -> comparison > 0;
            case "ge" -> comparison >= 0;
            case "lt" -> comparison < 0;
            case "le" -> comparison <= 0;
            default -> false;
        };
        return matched ? PredicateVerdict.MATCH : PredicateVerdict.NO_MATCH;
    }

    private static Instant eventReference(RuleExecutionContext context) {
        if (context != null && context.event() != null) {
            JsonNode timestamp = fieldValue(context.event(), "event.timestamp");
            if (timestamp != null && timestamp.isTextual()) {
                try {
                    return Instant.parse(timestamp.asText());
                } catch (RuntimeException ignored) {
                    // 时间戳非法时回落到当前时间
                }
            }
        }
        return Instant.now();
    }

    private static PredicateVerdict combineAll(List<RulePredicate> children, RuleExecutionContext context) {
        boolean unknown = false;
        for (RulePredicate child : children) {
            PredicateVerdict verdict = child.evaluate(context);
            if (verdict == PredicateVerdict.NO_MATCH) {
                return PredicateVerdict.NO_MATCH;
            }
            if (verdict == PredicateVerdict.UNKNOWN) {
                unknown = true;
            }
        }
        return unknown ? PredicateVerdict.UNKNOWN : PredicateVerdict.MATCH;
    }

    private static PredicateVerdict combineAny(List<RulePredicate> children, RuleExecutionContext context) {
        boolean unknown = false;
        for (RulePredicate child : children) {
            PredicateVerdict verdict = child.evaluate(context);
            if (verdict == PredicateVerdict.MATCH) {
                return PredicateVerdict.MATCH;
            }
            if (verdict == PredicateVerdict.UNKNOWN) {
                unknown = true;
            }
        }
        return unknown ? PredicateVerdict.UNKNOWN : PredicateVerdict.NO_MATCH;
    }

    private static PredicateVerdict negate(PredicateVerdict verdict) {
        return switch (verdict) {
            case MATCH -> PredicateVerdict.NO_MATCH;
            case NO_MATCH -> PredicateVerdict.MATCH;
            case UNKNOWN -> PredicateVerdict.UNKNOWN;
        };
    }

    private static PredicateVerdict evaluateTimeWindow(
            RuleExecutionContext context, Duration size, String agg) {
        List<JsonNode> history = withinWindow(context, size);
        if (history.isEmpty()) {
            return PredicateVerdict.NO_MATCH;
        }
        return switch (agg) {
            case "count", "rate" -> PredicateVerdict.MATCH;
            case "sum" -> sumBytes(history).signum() > 0
                    ? PredicateVerdict.MATCH
                    : PredicateVerdict.NO_MATCH;
            case "distinct" -> distinctDestinations(history).isEmpty()
                    ? PredicateVerdict.NO_MATCH
                    : PredicateVerdict.MATCH;
            default -> PredicateVerdict.UNKNOWN;
        };
    }

    private static List<JsonNode> withinWindow(RuleExecutionContext context, Duration size) {
        Instant reference = null;
        JsonNode timestamp = fieldValue(context.event(), "event.timestamp");
        if (timestamp != null && timestamp.isTextual()) {
            try {
                reference = Instant.parse(timestamp.asText());
            } catch (RuntimeException ex) {
                reference = null;
            }
        }
        if (reference == null) {
            return context.history();
        }
        Instant lowerBound = reference.minus(size);
        List<JsonNode> selected = new ArrayList<>();
        for (JsonNode item : context.history()) {
            JsonNode itemTimestamp = fieldValue(item, "event.timestamp");
            if (itemTimestamp == null || !itemTimestamp.isTextual()) {
                selected.add(item);
                continue;
            }
            try {
                Instant instant = Instant.parse(itemTimestamp.asText());
                if (!instant.isBefore(lowerBound) && !instant.isAfter(reference)) {
                    selected.add(item);
                }
            } catch (RuntimeException ex) {
                // 无法解析时间的历史事件不参与时间窗聚合
            }
        }
        return selected;
    }

    private static BigDecimal sumBytes(List<JsonNode> history) {
        BigDecimal sum = BigDecimal.ZERO;
        for (JsonNode item : history) {
            JsonNode bytes = fieldValue(item, "event.bytes");
            if (bytes != null && bytes.isNumber()) {
                sum = sum.add(bytes.decimalValue());
            }
        }
        return sum;
    }

    private static Set<String> distinctDestinations(List<JsonNode> history) {
        Set<String> destinations = new LinkedHashSet<>();
        for (JsonNode item : history) {
            JsonNode dstIp = fieldValue(item, "event.dst_ip");
            if (dstIp != null && dstIp.isTextual()) {
                destinations.add(dstIp.asText());
            }
        }
        return destinations;
    }

    private static PredicateVerdict compareOrdered(
            JsonNode actual, JsonNode expected, RuleField.FieldType type, String op) {
        Optional<Integer> comparison = switch (type) {
            case NUMBER -> {
                if (!actual.isNumber() || expected == null || !expected.isNumber()) {
                    yield Optional.empty();
                }
                yield Optional.of(actual.decimalValue().compareTo(expected.decimalValue()));
            }
            case DATETIME -> {
                if (!actual.isTextual() || expected == null || !expected.isTextual()) {
                    yield Optional.empty();
                }
                try {
                    yield Optional.of(
                            Instant.parse(actual.asText()).compareTo(Instant.parse(expected.asText())));
                } catch (RuntimeException ex) {
                    yield Optional.empty();
                }
            }
            default -> Optional.empty();
        };
        if (comparison.isEmpty()) {
            return PredicateVerdict.UNKNOWN;
        }
        int result = comparison.get();
        boolean matched = switch (op) {
            case "gt" -> result > 0;
            case "ge" -> result >= 0;
            case "lt" -> result < 0;
            case "le" -> result <= 0;
            default -> false;
        };
        return matched ? PredicateVerdict.MATCH : PredicateVerdict.NO_MATCH;
    }

    private static boolean scalarEquals(JsonNode actual, JsonNode expected, RuleField.FieldType type) {
        if (expected == null) {
            return false;
        }
        return switch (type) {
            case NUMBER -> actual.isNumber() && expected.isNumber()
                    && actual.decimalValue().compareTo(expected.decimalValue()) == 0;
            case BOOLEAN -> actual.isBoolean() && expected.isBoolean()
                    && actual.asBoolean() == expected.asBoolean();
            case DATETIME -> {
                if (!actual.isTextual() || !expected.isTextual()) {
                    yield false;
                }
                try {
                    yield Instant.parse(actual.asText()).equals(Instant.parse(expected.asText()));
                } catch (RuntimeException ex) {
                    yield false;
                }
            }
            default -> actual.isTextual() && expected.isTextual()
                    && actual.asText().equals(expected.asText());
        };
    }

    private static JsonNode fieldValue(JsonNode event, String path) {
        if (event == null) {
            return null;
        }
        JsonNode current = event;
        for (String part : path.split("\\.")) {
            if (current == null || !current.isObject()) {
                return null;
            }
            current = current.get(part);
            if (current == null || current.isNull()) {
                return null;
            }
        }
        return current;
    }

    /**
     * 规则内容指纹：忽略 {@code version} 字段，用于发布幂等判定。
     */
    public String contentChecksum(JsonNode rule) {
        ObjectNode copy = (ObjectNode) rule.deepCopy();
        copy.remove("version");
        return checksum(copy);
    }

    private String checksum(JsonNode rule) {
        String canonical = objectMapper.writeValueAsString(canonicalize(rule));
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            return HexFormat.of().formatHex(digest.digest(canonical.getBytes(StandardCharsets.UTF_8)));
        } catch (NoSuchAlgorithmException ex) {
            throw new IllegalStateException("JVM 不支持 SHA-256", ex);
        }
    }

    private JsonNode canonicalize(JsonNode node) {
        if (node.isObject()) {
            ObjectNode result = objectMapper.createObjectNode();
            node.propertyNames().stream()
                    .sorted()
                    .forEach(name -> result.set(name, canonicalize(node.get(name))));
            return result;
        }
        if (node.isArray()) {
            ArrayNode result = objectMapper.createArrayNode();
            for (JsonNode child : node.values()) {
                result.add(canonicalize(child));
            }
            return result;
        }
        return node;
    }
}
