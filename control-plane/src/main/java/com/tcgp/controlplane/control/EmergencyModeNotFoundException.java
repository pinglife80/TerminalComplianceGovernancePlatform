package com.tcgp.controlplane.control;

/** 解除不存在的应急模式开关时抛出。 */
public class EmergencyModeNotFoundException extends RuntimeException {

    public EmergencyModeNotFoundException(String mode) {
        super("当前作用域尚未启用 " + mode);
    }
}
