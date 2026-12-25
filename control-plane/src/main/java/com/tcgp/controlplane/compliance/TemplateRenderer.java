package com.tcgp.controlplane.compliance;

import com.tcgp.controlplane.compliance.ComplianceExceptions.Validation;
import com.tcgp.controlplane.compliance.ComplianceModels.RuleTemplate;
import com.tcgp.controlplane.rule.RuleValidationError;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import org.springframework.stereotype.Component;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ArrayNode;
import tools.jackson.databind.node.ObjectNode;

/**
 * 将合规模板规则 DSL 中的 ${param} 占位符按默认参数与裁剪参数渲染为可发布规则 DSL。
 * 仅允许参数 schema 或模板占位符声明的参数，拒绝未知参数、缺失必填参数与非标量值。
 */
@Component
public class TemplateRenderer {

    private static final Pattern PLACEHOLDER = Pattern.compile("\\$\\{([A-Za-z][A-Za-z0-9_]{0,63})}");

    private final ObjectMapper objectMapper;

    public TemplateRenderer(ObjectMapper objectMapper) {
        this.objectMapper = objectMapper;
    }

    public JsonNode render(RuleTemplate template, Map<String, Object> providedParams) {
        JsonNode params = resolveParams(template, providedParams);
        JsonNode rendered = renderNode(template.ruleDsl(), params, "$");
        if (rendered == null || !rendered.isObject()) {
            throw new Validation("$.ruleDsl", "RULE_DSL_INVALID", "模板规则 DSL 必须为 JSON 对象");
        }
        return rendered;
    }

    public JsonNode resolveParams(RuleTemplate template, Map<String, Object> providedParams) {
        JsonNode defaults = template.defaultParams();
        if (defaults == null || !defaults.isObject()) {
            throw new Validation("$.defaultParams", "DEFAULT_PARAMS_INVALID", "模板默认参数必须为 JSON 对象");
        }
        JsonNode provided = objectMapper.valueToTree(providedParams == null ? Map.of() : providedParams);
        if (provided == null || !provided.isObject()) {
            throw new Validation("$.params", "PARAMS_INVALID", "裁剪参数必须为 JSON 对象");
        }

        Set<String> placeholders = new LinkedHashSet<>();
        collectPlaceholders(template.ruleDsl(), placeholders);
        Set<String> schemaParams = schemaParams(template);

        List<RuleValidationError> errors = new ArrayList<>();
        provided.properties().forEach(entry -> {
            String name = entry.getKey();
            JsonNode value = entry.getValue();
            if (!placeholders.contains(name) && !schemaParams.contains(name)) {
                errors.add(new RuleValidationError(
                        "$.params." + name, "UNKNOWN_PARAM", "参数未在模板参数 schema 或占位符中声明"));
            } else if (value == null || value.isNull() || !isScalar(value)) {
                errors.add(new RuleValidationError(
                        "$.params." + name, "PARAM_TYPE_INVALID", "参数值必须为字符串、数字或布尔值"));
            }
        });

        ObjectNode merged = (ObjectNode) defaults.deepCopy();
        provided.properties().forEach(entry -> {
            if (entry.getValue() != null && isScalar(entry.getValue())) {
                merged.set(entry.getKey(), entry.getValue().deepCopy());
            }
        });

        for (String placeholder : placeholders) {
            JsonNode value = merged.get(placeholder);
            if (value == null || value.isNull()) {
                errors.add(new RuleValidationError(
                        "$.params." + placeholder, "PARAM_REQUIRED", "缺少模板占位符参数 " + placeholder));
            } else if (!isScalar(value)) {
                errors.add(new RuleValidationError(
                        "$.params." + placeholder, "PARAM_TYPE_INVALID", "参数值必须为字符串、数字或布尔值"));
            } else {
                validateSchemaType(template, placeholder, value, errors);
            }
        }
        if (!errors.isEmpty()) {
            throw new Validation(errors);
        }
        return merged;
    }

    private Set<String> schemaParams(RuleTemplate template) {
        Set<String> names = new LinkedHashSet<>();
        JsonNode schema = template.parameterSchema();
        if (schema != null && schema.isObject()) {
            JsonNode properties = schema.get("properties");
            if (properties != null && properties.isObject()) {
                properties.properties().forEach(entry -> names.add(entry.getKey()));
            }
        }
        return names;
    }

    private static void validateSchemaType(
            RuleTemplate template,
            String name,
            JsonNode value,
            List<RuleValidationError> errors) {
        JsonNode schema = template.parameterSchema();
        if (schema == null || !schema.isObject()) {
            return;
        }
        JsonNode property = schema.path("properties").path(name);
        String type = property.path("type").asText("");
        if (type.isEmpty()) {
            return;
        }
        boolean matches = switch (type) {
            case "boolean" -> value.isBoolean();
            case "integer" -> value.isIntegralNumber();
            case "number" -> value.isNumber();
            case "string" -> value.isTextual();
            default -> true;
        };
        if (!matches) {
            errors.add(new RuleValidationError(
                    "$.params." + name, "PARAM_TYPE_MISMATCH", "参数类型与模板 schema 不一致，期望 " + type));
        }
    }

    private static boolean isScalar(JsonNode value) {
        return value.isTextual() || value.isNumber() || value.isBoolean();
    }

    private static void collectPlaceholders(JsonNode node, Set<String> names) {
        if (node == null) {
            return;
        }
        if (node.isTextual()) {
            Matcher matcher = PLACEHOLDER.matcher(node.asText());
            while (matcher.find()) {
                names.add(matcher.group(1));
            }
        } else if (node.isObject()) {
            node.properties().forEach(entry -> collectPlaceholders(entry.getValue(), names));
        } else if (node.isArray()) {
            node.forEach(item -> collectPlaceholders(item, names));
        }
    }

    private JsonNode renderNode(JsonNode node, JsonNode params, String path) {
        if (node == null) {
            return null;
        }
        if (node.isTextual()) {
            String text = node.asText();
            Matcher exact = PLACEHOLDER.matcher(text);
            if (exact.matches()) {
                JsonNode value = params.path(exact.group(1));
                if (value.isMissingNode() || value.isNull()) {
                    throw new Validation(path, "PARAM_REQUIRED", "渲染规则缺少参数 " + exact.group(1));
                }
                return value.deepCopy();
            }
            if (!text.contains("${")) {
                return objectMapper.getNodeFactory().stringNode(text);
            }
            Matcher matcher = PLACEHOLDER.matcher(text);
            StringBuilder replaced = new StringBuilder();
            while (matcher.find()) {
                JsonNode value = params.path(matcher.group(1));
                if (value.isMissingNode() || value.isNull() || !isScalar(value)) {
                    throw new Validation(path, "PARAM_REQUIRED", "渲染规则缺少参数 " + matcher.group(1));
                }
                matcher.appendReplacement(replaced, Matcher.quoteReplacement(value.asText()));
            }
            matcher.appendTail(replaced);
            String result = replaced.toString();
            if (result.contains("${")) {
                throw new Validation(path, "PLACEHOLDER_UNRESOLVED", "规则模板存在未解析占位符");
            }
            return objectMapper.getNodeFactory().stringNode(result);
        }
        if (node.isObject()) {
            ObjectNode object = objectMapper.createObjectNode();
            node.properties().forEach(entry ->
                    object.set(entry.getKey(), renderNode(entry.getValue(), params, path + "." + entry.getKey())));
            return object;
        }
        if (node.isArray()) {
            ArrayNode array = objectMapper.createArrayNode();
            for (int index = 0; index < node.size(); index++) {
                array.add(renderNode(node.get(index), params, path + "[" + index + "]"));
            }
            return array;
        }
        return node.deepCopy();
    }
}
