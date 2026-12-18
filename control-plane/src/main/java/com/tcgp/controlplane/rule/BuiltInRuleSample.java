package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.annotation.PostConstruct;
import java.io.IOException;
import java.io.InputStream;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import org.springframework.core.io.ClassPathResource;
import org.springframework.stereotype.Component;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

/**
 * 内置规则样例，启动时完成校验与编译，确保 DSL、Schema 与编译器始终一致。
 */
@Component
public class BuiltInRuleSample {

    private static final String SAMPLE_LOCATION = "rules/samples/R-USB-001.json";
    private static final UUID SAMPLE_TENANT =
            UUID.fromString("00000000-0000-0000-0000-000000000001");
    private static final UUID SAMPLE_REGION =
            UUID.fromString("00000000-0000-0000-0000-000000000002");

    private final RuleDslValidator validator;
    private final RuleCompiler compiler;
    private final ObjectMapper objectMapper;
    private JsonNode dsl;
    private CompiledRule compiled;

    public BuiltInRuleSample(
            RuleDslValidator validator, RuleCompiler compiler, ObjectMapper objectMapper) {
        this.validator = validator;
        this.compiler = compiler;
        this.objectMapper = objectMapper;
    }

    @PostConstruct
    void load() {
        ClassPathResource resource = new ClassPathResource(SAMPLE_LOCATION);
        try (InputStream in = resource.getInputStream()) {
            dsl = objectMapper.readTree(in);
        } catch (IOException ex) {
            throw new IllegalStateException("内置规则样例加载失败: " + SAMPLE_LOCATION, ex);
        }
        TenantContext context = new TenantContext(
                SAMPLE_TENANT, SAMPLE_REGION, "builtin", Set.of(Role.ADMIN), "builtin-rule");
        List<RuleValidationError> errors = validator.validate(context, dsl);
        if (!errors.isEmpty()) {
            throw new IllegalStateException("内置规则样例校验失败: " + errors);
        }
        compiled = compiler.compile(SAMPLE_TENANT, dsl);
    }

    public JsonNode dsl() {
        return dsl.deepCopy();
    }

    public CompiledRule compiled() {
        return compiled;
    }
}
