package com.tcgp.controlplane.policy;

/** 策略不存在或不在当前租户/区域范围。 */
public class PolicyNotFoundException extends RuntimeException {
    public PolicyNotFoundException(String message) {
        super(message);
    }
}
