package com.tcgp.controlplane.security.breakglass;

import java.util.Optional;

/** break-glass 凭证校验器来源；由外部 Secret/KMS/Vault 挂载文件实现。 */
public interface BreakGlassCredentialProvider {

    Optional<BreakGlassCredential> load();
}
