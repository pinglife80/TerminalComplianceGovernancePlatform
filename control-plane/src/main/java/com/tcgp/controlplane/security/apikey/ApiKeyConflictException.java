package com.tcgp.controlplane.security.apikey;

/** API Key 状态冲突（例如轮换已吊销或已过期的密钥）。 */
public class ApiKeyConflictException extends RuntimeException {
    public ApiKeyConflictException(String message) {
        super(message);
    }
}
