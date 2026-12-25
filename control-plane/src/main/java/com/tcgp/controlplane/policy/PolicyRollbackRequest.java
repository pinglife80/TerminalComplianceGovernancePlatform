package com.tcgp.controlplane.policy;

/** 策略回滚请求：回滚到指定历史版本，生成新的策略版本。 */
public record PolicyRollbackRequest(Integer version, String note) {}
