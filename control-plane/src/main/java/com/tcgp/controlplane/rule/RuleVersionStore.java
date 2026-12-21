package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.time.temporal.ChronoUnit;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ObjectNode;

@Service
@Transactional(readOnly = true)
public class RuleVersionStore {

    private final RuleVersionRepository repository;
    private final RuleDslValidator validator;
    private final RuleCompiler compiler;
    private final ObjectMapper objectMapper;

    public RuleVersionStore(
            RuleVersionRepository repository,
            RuleDslValidator validator,
            RuleCompiler compiler,
            ObjectMapper objectMapper) {
        this.repository = repository;
        this.validator = validator;
        this.compiler = compiler;
        this.objectMapper = objectMapper;
    }

    @Transactional
    public synchronized PublishedRule publish(TenantContext context, JsonNode dsl) {
        List<RuleValidationError> errors = validator.validate(context, dsl);
        if (!errors.isEmpty()) {
            throw new RuleValidationException(errors);
        }

        String ruleId = dsl.get("id").asText();
        repository.scope(context.tenantId());
        repository.lockRule(context.tenantId(), ruleId);
        int latest = repository.latestVersion(context.tenantId(), ruleId);
        int nextVersion = latest == 0 ? Math.max(1, dsl.get("version").asInt(1)) : latest + 1;

        ObjectNode publishedDsl = (ObjectNode) dsl.deepCopy();
        publishedDsl.put("version", nextVersion);
        CompiledRule compiled = compiler.compile(context.tenantId(), publishedDsl);
        PublishedRule published = new PublishedRule(
                ruleId, nextVersion, compiled.checksum(), objectMapper.readTree(objectMapper.writeValueAsString(publishedDsl)));
        repository.insert(
                context.tenantId(),
                published,
                context.userId(),
                Instant.now().truncatedTo(ChronoUnit.MICROS));
        return copy(published);
    }

    public List<PublishedRule> history(UUID tenantId, String ruleId) {
        repository.scope(tenantId);
        return repository.history(tenantId, ruleId).stream().map(RuleVersionStore::copy).toList();
    }

    public Optional<PublishedRule> at(UUID tenantId, String ruleId, int version) {
        repository.scope(tenantId);
        return repository.at(tenantId, ruleId, version).map(RuleVersionStore::copy);
    }

    public Optional<PublishedRule> latest(UUID tenantId, String ruleId) {
        repository.scope(tenantId);
        return repository.latest(tenantId, ruleId).map(RuleVersionStore::copy);
    }

    private static PublishedRule copy(PublishedRule rule) {
        return new PublishedRule(rule.ruleId(), rule.version(), rule.checksum(), rule.dsl().deepCopy());
    }

    public record PublishedRule(String ruleId, int version, String checksum, JsonNode dsl) {
    }
}
