package com.tcgp.controlplane.security.breakglass;

import java.util.Arrays;

/**
 * break-glass 凭证校验器：只保存 PBKDF2-SHA256 盐与派生校验值，不保存明文口令。
 */
public record BreakGlassCredential(String accountId, byte[] salt, byte[] verifier, int iterations) {

    public BreakGlassCredential {
        accountId = accountId == null ? "" : accountId.trim();
        salt = salt == null ? new byte[0] : Arrays.copyOf(salt, salt.length);
        verifier = verifier == null ? new byte[0] : Arrays.copyOf(verifier, verifier.length);
    }

    @Override
    public String toString() {
        return "BreakGlassCredential[accountId=" + accountId + ", iterations=" + iterations + "]";
    }
}
