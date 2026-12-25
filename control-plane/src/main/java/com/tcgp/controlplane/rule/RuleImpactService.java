package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import org.springframework.stereotype.Service;
import tools.jackson.databind.JsonNode;

/**
 * 规则影响面评估：基于脱敏样本事件估算命中设备数与命中率（系统设计 §5.5 校验链）。
 * 样本必须提供 deviceId 用于去重设备；可按需提供 totalDevices 按样本比例外推预计命中设备数。
 */
@Service
public class RuleImpactService {

    private static final String ENGINE_VERSION = "1.0.0";
    private static final int MAX_SAMPLES = 1000;
    private static final int MAX_DEVICE_ID_LENGTH = 128;
    private static final long MAX_TOTAL_DEVICES = 10_000_000L;

    private final RuleDslValidator validator;
    private final RuleCompiler compiler;

    public RuleImpactService(RuleDslValidator validator, RuleCompiler compiler) {
        this.validator = validator;
        this.compiler = compiler;
    }

    public ImpactReport evaluate(TenantContext context, ImpactRequest request) {
        if (request == null || request.rule() == null || !request.rule().isObject()) {
            throw new RuleValidationException(List.of(new RuleValidationError(
                    "$.rule", "RULE_REQUIRED", "必须提供待评估的规则")));
        }
        List<RuleValidationError> errors = new ArrayList<>();
        errors.addAll(validator.validate(context, request.rule()));
        List<ImpactSample> samples = request.samples() == null ? List.of() : request.samples();
        if (samples.isEmpty()) {
            errors.add(new RuleValidationError(
                    "$.samples", "SAMPLES_REQUIRED", "至少提供 1 条脱敏样本事件用于影响面评估"));
        }
        if (samples.size() > MAX_SAMPLES) {
            errors.add(new RuleValidationError(
                    "$.samples", "SAMPLES_TOO_MANY", "影响面评估样本不能超过 " + MAX_SAMPLES + " 条"));
        }
        Set<String> sampledDevices = new HashSet<>();
        for (int i = 0; i < samples.size(); i++) {
            ImpactSample sample = samples.get(i);
            String base = "$.samples[" + i + "]";
            if (sample == null) {
                errors.add(new RuleValidationError(base, "SAMPLE_INVALID", "样本不能为空"));
                continue;
            }
            String deviceId = sample.deviceId() == null ? "" : sample.deviceId().trim();
            if (deviceId.isEmpty()) {
                errors.add(new RuleValidationError(
                        base + ".deviceId", "DEVICE_ID_REQUIRED", "样本必须提供 deviceId 用于设备去重"));
            } else if (deviceId.length() > MAX_DEVICE_ID_LENGTH) {
                errors.add(new RuleValidationError(
                        base + ".deviceId",
                        "DEVICE_ID_TOO_LONG",
                        "deviceId 不能超过 " + MAX_DEVICE_ID_LENGTH + " 字符"));
            } else {
                sampledDevices.add(deviceId);
            }
            if (sample.event() == null || !sample.event().isObject()) {
                errors.add(new RuleValidationError(
                        base + ".event", "EVENT_REQUIRED", "样本必须提供事件对象"));
            }
            List<JsonNode> history = sample.history();
            if (history != null) {
                for (int j = 0; j < history.size(); j++) {
                    JsonNode item = history.get(j);
                    if (item == null || !item.isObject()) {
                        errors.add(new RuleValidationError(
                                base + ".history[" + j + "]",
                                "HISTORY_INVALID",
                                "历史事件必须为对象"));
                    }
                }
            }
        }
        Long totalDevices = request.totalDevices();
        if (totalDevices != null) {
            if (totalDevices < 0 || totalDevices > MAX_TOTAL_DEVICES) {
                errors.add(new RuleValidationError(
                        "$.totalDevices",
                        "TOTAL_DEVICES_INVALID",
                        "totalDevices 必须在 0 到 " + MAX_TOTAL_DEVICES + " 之间"));
            } else if (!sampledDevices.isEmpty() && totalDevices < sampledDevices.size()) {
                errors.add(new RuleValidationError(
                        "$.totalDevices",
                        "TOTAL_DEVICES_INVALID",
                        "totalDevices 不能小于样本去重设备数 " + sampledDevices.size()));
            }
        }
        if (!errors.isEmpty()) {
            throw new RuleValidationException(errors);
        }

        CompiledRule compiled = compiler.compile(context.tenantId(), request.rule());
        int matchedSamples = 0;
        Set<String> matchedDevices = new HashSet<>();
        for (ImpactSample sample : samples) {
            PredicateVerdict verdict = compiled.predicate().evaluate(
                    new RuleExecutionContext(sample.event(), sample.history()));
            if (verdict == PredicateVerdict.MATCH) {
                matchedSamples++;
                matchedDevices.add(sample.deviceId().trim());
            }
        }
        int distinctSampled = sampledDevices.size();
        double hitRate = distinctSampled == 0
                ? 0
                : round4(matchedDevices.size() / (double) distinctSampled);
        long estimated = matchedDevices.size();
        if (totalDevices != null && distinctSampled > 0 && totalDevices > 0) {
            estimated = (matchedDevices.size() * totalDevices + distinctSampled - 1) / distinctSampled;
        }
        return new ImpactReport(
                compiled.ruleId(),
                compiled.version(),
                ENGINE_VERSION,
                samples.size(),
                distinctSampled,
                matchedSamples,
                matchedDevices.size(),
                hitRate,
                estimated,
                totalDevices,
                Instant.now());
    }

    private static double round4(double value) {
        return Math.round(value * 10000.0) / 10000.0;
    }

    public record ImpactRequest(JsonNode rule, List<ImpactSample> samples, Long totalDevices) {
    }

    public record ImpactSample(String deviceId, JsonNode event, List<JsonNode> history) {
    }

    public record ImpactReport(
            String ruleId,
            int ruleVersion,
            String engineVersion,
            int sampleSize,
            int sampledDevices,
            int matchedSamples,
            int matchedDevices,
            double hitRate,
            long estimatedDeviceCount,
            Long totalDevices,
            Instant evaluatedAt) {
    }
}
