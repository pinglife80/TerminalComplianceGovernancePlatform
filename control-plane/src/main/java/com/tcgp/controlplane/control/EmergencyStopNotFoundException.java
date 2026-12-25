package com.tcgp.controlplane.control;

/** 解除急停时对应作用域不存在开关记录。 */
public class EmergencyStopNotFoundException extends RuntimeException {

    public EmergencyStopNotFoundException(String scope) {
        super("急停开关不存在: scope=" + scope);
    }
}
