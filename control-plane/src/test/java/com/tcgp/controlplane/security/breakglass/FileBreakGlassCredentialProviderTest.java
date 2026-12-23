package com.tcgp.controlplane.security.breakglass;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Base64;
import java.util.List;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;
import tools.jackson.databind.ObjectMapper;

/** break-glass 凭证文件加载与 fail-closed 校验；文件只含 PBKDF2 校验器，不含明文口令。 */
class FileBreakGlassCredentialProviderTest {

    private static final ObjectMapper JSON = new ObjectMapper();

    @TempDir
    Path tempDir;

    @Test
    void loadsVerifierFileWithoutPlaintextPassword() throws Exception {
        Path file = write("valid.json", validJson("break-glass", 10000));
        BreakGlassProperties properties = properties(file);
        FileBreakGlassCredentialProvider provider = new FileBreakGlassCredentialProvider(properties, JSON);
        BreakGlassCredential credential = provider.load().orElseThrow();
        assertThat(credential.accountId()).isEqualTo("break-glass");
        assertThat(credential.salt()).hasSize(16);
        assertThat(credential.verifier()).hasSize(32);
        assertThat(credential.iterations()).isEqualTo(10000);
        assertThat(credential.toString()).doesNotContain("verifier");
    }

    @Test
    void disabledProviderDoesNotRequireFile() {
        BreakGlassProperties properties = new BreakGlassProperties();
        properties.setEnabled(false);
        properties.setCredentialFile(tempDir.resolve("absent.json").toString());
        assertThat(new FileBreakGlassCredentialProvider(properties, JSON).load()).isEmpty();
    }

    @Test
    void rejectsMissingInvalidOrMismatchedCredentialFiles() throws Exception {
        Path missing = tempDir.resolve("missing.json");
        assertThatThrownBy(() -> new FileBreakGlassCredentialProvider(properties(missing), JSON))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("不存在或不可读");

        Path invalidJson = write("invalid.json", "{not-json");
        assertThatThrownBy(() -> new FileBreakGlassCredentialProvider(properties(invalidJson), JSON))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("合法 JSON");

        Path wrongAccount = write("wrong-account.json", validJson("other-account", 10000));
        assertThatThrownBy(() -> new FileBreakGlassCredentialProvider(properties(wrongAccount), JSON))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("accountId");

        Path weak = write("weak.json", validJson("break-glass", 1000));
        assertThatThrownBy(() -> new FileBreakGlassCredentialProvider(properties(weak), JSON))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("iterations");

        String badVerifier = validJson("break-glass", 10000)
                .replace(Base64.getEncoder().encodeToString(new byte[32]),
                        Base64.getEncoder().encodeToString(new byte[16]));
        Path shortVerifier = write("short-verifier.json", badVerifier);
        assertThatThrownBy(() -> new FileBreakGlassCredentialProvider(properties(shortVerifier), JSON))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("verifier");
    }

    private Path write(String name, String content) throws Exception {
        Path file = tempDir.resolve(name);
        Files.writeString(file, content);
        return file;
    }

    private static BreakGlassProperties properties(Path file) {
        BreakGlassProperties properties = new BreakGlassProperties();
        properties.setEnabled(true);
        properties.setAccountId("break-glass");
        properties.setTenantId(UUID.fromString("11111111-1111-4111-8111-111111111111"));
        properties.setRegionIds(List.of(UUID.fromString("22222222-2222-4222-8222-222222222222")));
        properties.setCredentialFile(file.toString());
        return properties;
    }

    private static String validJson(String accountId, int iterations) {
        String salt = Base64.getEncoder().encodeToString(new byte[16]);
        String verifier = Base64.getEncoder().encodeToString(new byte[32]);
        return "{\"accountId\":\"" + accountId
                + "\",\"salt\":\"" + salt
                + "\",\"verifier\":\"" + verifier
                + "\",\"iterations\":" + iterations + "}";
    }
}
