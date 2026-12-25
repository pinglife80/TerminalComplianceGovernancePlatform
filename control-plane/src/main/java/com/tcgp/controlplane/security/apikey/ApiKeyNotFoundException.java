package com.tcgp.controlplane.security.apikey;

/** API Key 不存在或不在当前租户/区域范围。 */
public class ApiKeyNotFoundException extends RuntimeException {
    public ApiKeyNotFoundException(String message) {
        super(message);
    }
}
