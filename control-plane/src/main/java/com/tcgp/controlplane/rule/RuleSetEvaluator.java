package com.tcgp.controlplane.rule;

import jakarta.annotation.PreDestroy;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;
import org.springframework.stereotype.Service;

/**
 * 规则集评估：单条规则超时或异常只影响自身，其余规则继续执行。
 */
@Service
public class RuleSetEvaluator {

    private final ExecutorService executor = Executors.newCachedThreadPool(runnable -> {
        Thread thread = new Thread(runnable, "rule-evaluator");
        thread.setDaemon(true);
        return thread;
    });

    public List<RuleEvaluation> evaluate(
            List<CompiledRule> rules, RuleExecutionContext context, Duration timeout) {
        List<Future<RuleEvaluation>> futures = new ArrayList<>(rules.size());
        Instant now = Instant.now();
        for (CompiledRule rule : rules) {
            if (!rule.effectiveAt(now)) {
                futures.add(null);
                continue;
            }
            futures.add(executor.submit(() -> {
                long start = System.nanoTime();
                PredicateVerdict verdict = rule.predicate().evaluate(context);
                long elapsed = (System.nanoTime() - start) / 1_000_000;
                return new RuleEvaluation(
                        rule.ruleId(),
                        rule.version(),
                        verdict,
                        rule.risk(),
                        rule.actionType(),
                        verdict.name(),
                        elapsed);
            }));
        }

        List<RuleEvaluation> results = new ArrayList<>(rules.size());
        for (int i = 0; i < rules.size(); i++) {
            CompiledRule rule = rules.get(i);
            Future<RuleEvaluation> future = futures.get(i);
            if (future == null) {
                results.add(new RuleEvaluation(
                        rule.ruleId(), rule.version(), PredicateVerdict.NO_MATCH,
                        rule.risk(), rule.actionType(), "NOT_EFFECTIVE", 0));
                continue;
            }
            try {
                results.add(future.get(timeout.toMillis(), TimeUnit.MILLISECONDS));
            } catch (TimeoutException ex) {
                future.cancel(true);
                results.add(new RuleEvaluation(
                        rule.ruleId(), rule.version(), PredicateVerdict.UNKNOWN,
                        rule.risk(), rule.actionType(), "RULE_TIMEOUT", timeout.toMillis()));
            } catch (ExecutionException ex) {
                results.add(new RuleEvaluation(
                        rule.ruleId(), rule.version(), PredicateVerdict.UNKNOWN,
                        rule.risk(), rule.actionType(), "RULE_ERROR", 0));
            } catch (InterruptedException ex) {
                Thread.currentThread().interrupt();
                results.add(new RuleEvaluation(
                        rule.ruleId(), rule.version(), PredicateVerdict.UNKNOWN,
                        rule.risk(), rule.actionType(), "RULE_INTERRUPTED", 0));
            }
        }
        return List.copyOf(results);
    }

    @PreDestroy
    void shutdown() {
        executor.shutdownNow();
    }

    public record RuleEvaluation(
            String ruleId,
            int version,
            PredicateVerdict verdict,
            String risk,
            String actionType,
            String reason,
            long elapsedMs) {
    }
}
