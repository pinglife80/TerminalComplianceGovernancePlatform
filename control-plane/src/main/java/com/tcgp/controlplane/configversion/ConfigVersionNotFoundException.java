package com.tcgp.controlplane.configversion;

/** 配置版本不存在或不属于当前租户/区域。 */
public class ConfigVersionNotFoundException extends RuntimeException {
    public ConfigVersionNotFoundException(String message) {
        super(message);
    }
}
