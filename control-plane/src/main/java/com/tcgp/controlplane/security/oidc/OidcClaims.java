package com.tcgp.controlplane.security.oidc;

import java.util.ArrayList;
import java.util.List;
import tools.jackson.databind.JsonNode;

/**
 * ID Token 声明读取适配：兼容数组与空格/逗号分隔字符串两类常见 IdP 输出。
 */
public record OidcClaims(JsonNode node) {

    public String text(String name) {
        JsonNode value = node == null ? null : node.get(name);
        if (value == null || value.isNull() || !value.isTextual()) {
            return null;
        }
        String trimmed = value.asText().trim();
        return trimmed.isEmpty() ? null : trimmed;
    }

    public List<String> stringList(String name) {
        JsonNode value = node == null ? null : node.get(name);
        if (value == null || value.isNull()) {
            return List.of();
        }
        List<String> result = new ArrayList<>();
        if (value.isArray()) {
            for (JsonNode item : value.values()) {
                if (item.isTextual()) {
                    addTokens(item.asText(), result);
                }
            }
        } else if (value.isTextual()) {
            addTokens(value.asText(), result);
        }
        return List.copyOf(result);
    }

    public Long epochSeconds(String name) {
        JsonNode value = node == null ? null : node.get(name);
        if (value == null || value.isNull() || !value.isNumber()) {
            return null;
        }
        return value.asLong();
    }

    private static void addTokens(String raw, List<String> target) {
        if (raw == null) {
            return;
        }
        for (String token : raw.trim().split("[\\s,]+")) {
            String candidate = token.trim();
            if (!candidate.isEmpty()) {
                target.add(candidate);
            }
        }
    }
}
