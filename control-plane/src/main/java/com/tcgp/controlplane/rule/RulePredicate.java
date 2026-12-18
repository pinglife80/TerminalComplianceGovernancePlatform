package com.tcgp.controlplane.rule;

/**
 * 编译后的条件表达式，只做纯计算，不产生副作用。
 */
@FunctionalInterface
public interface RulePredicate {

    PredicateVerdict evaluate(RuleExecutionContext context);
}
