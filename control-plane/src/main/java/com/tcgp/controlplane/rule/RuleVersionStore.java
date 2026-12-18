package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.security.TenantContext;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import org.springframework.stereotype.Service;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ObjectNode;

/**
 * 规则版本存储：每次发布生成新版本号，历史版本以序列化快照保存且不可修改。
 */
@Service
public class RuleVersionStore {

    private final Map<String, List<StoredRule>> versions = new ConcurrentHashMap<>();
    private final RuleDslValidator validator;
    private final RuleCompiler compiler;
    private final ObjectMapper objectMapper;

    public RuleVersionStore(
            RuleDslValidator validator, RuleCompiler compiler, ObjectMapper objectMapper) {
        this.validator = validator;
        this.compiler = compiler;
        this.objectMapper = objectMapper;
    }

    public synchronized PublishedRule publish(TenantContext context, JsonNode dsl) {
        List<RuleValidationError> errors = validator.validate(context, dsl);
        if (!errors.isEmpty()) {
            throw new RuleValidationException(errors);
        }

        String ruleId = dsl.get("id").asText();
        List<StoredRule> history =
                versions.computeIfAbsent(key(context.tenantId(), ruleId), key -> new ArrayList<>());
        int nextVersion = history.isEmpty()
                ? Math.max(1, dsl.get("version").asInt(1))
                : history.get(history.size() - 1).version() + 1;

        ObjectNode publishedDsl = (ObjectNode) dsl.deepCopy();
        publishedDsl.put("version", nextVersion);
        CompiledRule compiled = compiler.compile(context.tenantId(), publishedDsl);
        StoredRule stored = new StoredRule(
                nextVersion, compiled.checksum(), objectMapper.writeValueAsString(publishedDsl));
        history.add(stored);
        return new PublishedRule(ruleId, nextVersion, stored.checksum(), objectMapper.readTree(stored.dslJson()));
    }

    public List<PublishedRule> history(UUID tenantId, String ruleId) {
        List<StoredRule> stored = versions.getOrDefault(key(tenantId, ruleId), List.of());
        return stored.stream()
                .map(item -> new PublishedRule(
                        ruleId, item.version(), item.checksum(), objectMapper.readTree(item.dslJson())))
                .toList();
    }

    public Optional<PublishedRule> at(UUID tenantId, String ruleId, int version) {
        return versions.getOrDefault(key(tenantId, ruleId), List.of()).stream()
                .filter(item -> item.version() == version)
                .findFirst()
                .map(item -> new PublishedRule(
                        ruleId, item.version(), item.checksum(), objectMapper.readTree(item.dslJson())));
    }

    public Optional<PublishedRule> latest(UUID tenantId, String ruleId) {
        List<StoredRule> stored = versions.getOrDefault(key(tenantId, ruleId), List.of());
        if (stored.isEmpty()) {
            return Optional.empty();
        }
        StoredRule item = stored.get(stored.size() - 1);
        return Optional.of(new PublishedRule(
                ruleId, item.version(), item.checksum(), objectMapper.readTree(item.dslJson())));
    }

    private static String key(UUID tenantId, String ruleId) {
        return tenantId + "|" + ruleId;
    }

    private record StoredRule(int version, String checksum, String dslJson) {
    }

    public record PublishedRule(String ruleId, int version, String checksum, JsonNode dsl) {
    }
}
