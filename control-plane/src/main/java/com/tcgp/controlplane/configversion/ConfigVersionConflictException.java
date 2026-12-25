package com.tcgp.controlplane.configversion;

/** 配置版本冲突（重复版本号或非 DRAFT 状态重复发布）。 */
public class ConfigVersionConflictException extends RuntimeException {
    public ConfigVersionConflictException(String message) {
        super(message);
    }
}
