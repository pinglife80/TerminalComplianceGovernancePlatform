package com.tcgp.controlplane.security.breakglass;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.InvalidPathException;
import java.nio.file.Path;
import java.util.Base64;
import java.util.Optional;
import org.springframework.stereotype.Component;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

/**
 * 从外部 Secret/KMS/Vault 挂载文件读取 break-glass PBKDF2 校验器。
 *
 * <p>文件为 JSON：{@code accountId, salt(base64), verifier(base64), iterations}；
 * 不包含明文口令。文件缺失、格式错误或与配置账号不一致时启动 fail-closed。
 */
@Component
public class FileBreakGlassCredentialProvider implements BreakGlassCredentialProvider {

    private static final int MAX_FILE_BYTES = 8192;
    private static final int MIN_ITERATIONS = 10_000;
    private static final int MAX_ITERATIONS = 1_000_000;
    private static final int MIN_SALT_BYTES = 16;
    private static final int VERIFIER_BYTES = 32;

    private final BreakGlassCredential credential;

    public FileBreakGlassCredentialProvider(
            BreakGlassProperties properties, ObjectMapper objectMapper) {
        this.credential = properties.isEnabled()
                ? loadCredential(properties, objectMapper)
                : null;
    }

    @Override
    public Optional<BreakGlassCredential> load() {
        return Optional.ofNullable(credential);
    }

    private static BreakGlassCredential loadCredential(
            BreakGlassProperties properties, ObjectMapper objectMapper) {
        String rawPath = properties.normalizedCredentialFile();
        if (rawPath.isEmpty()) {
            throw new IllegalStateException("BREAK_GLASS_CREDENTIAL_FILE 不能为空");
        }
        Path path;
        try {
            path = Path.of(rawPath);
        } catch (InvalidPathException ex) {
            throw new IllegalStateException("BREAK_GLASS_CREDENTIAL_FILE 路径非法");
        }
        if (!Files.isRegularFile(path) || !Files.isReadable(path)) {
            throw new IllegalStateException("BREAK_GLASS_CREDENTIAL_FILE 不存在或不可读: " + rawPath);
        }
        String content;
        try {
            if (Files.size(path) > MAX_FILE_BYTES) {
                throw new IllegalStateException("BREAK_GLASS_CREDENTIAL_FILE 超过大小限制");
            }
            content = Files.readString(path, StandardCharsets.UTF_8);
        } catch (IOException ex) {
            throw new IllegalStateException("读取 BREAK_GLASS_CREDENTIAL_FILE 失败: " + rawPath);
        }
        JsonNode root;
        try {
            root = objectMapper.readTree(content);
        } catch (RuntimeException ex) {
            throw new IllegalStateException("BREAK_GLASS_CREDENTIAL_FILE 不是合法 JSON");
        }
        if (root == null || !root.isObject()) {
            throw new IllegalStateException("BREAK_GLASS_CREDENTIAL_FILE 必须为 JSON 对象");
        }
        String accountId = requiredText(root, "accountId");
        if (!properties.normalizedAccountId().equals(accountId)) {
            throw new IllegalStateException("BREAK_GLASS_CREDENTIAL_FILE accountId 与配置不一致");
        }
        byte[] salt = decodeSalt(root);
        if (salt.length < MIN_SALT_BYTES || salt.length > 64) {
            throw new IllegalStateException("BREAK_GLASS_CREDENTIAL_FILE salt 长度必须为 16-64 字节");
        }
        byte[] verifier = decodeVerifier(root);
        int iterations = root.path("iterations").asInt(0);
        if (iterations < MIN_ITERATIONS || iterations > MAX_ITERATIONS) {
            throw new IllegalStateException(
                    "BREAK_GLASS_CREDENTIAL_FILE iterations 必须在 "
                            + MIN_ITERATIONS + "-" + MAX_ITERATIONS + " 之间");
        }
        return new BreakGlassCredential(accountId, salt, verifier, iterations);
    }

    private static String requiredText(JsonNode root, String field) {
        JsonNode node = root.get(field);
        if (node == null || !node.isString() || node.asText().isBlank()) {
            throw new IllegalStateException("BREAK_GLASS_CREDENTIAL_FILE 缺少字段: " + field);
        }
        return node.asText().trim();
    }

    private static byte[] decodeSalt(JsonNode root) {
        return decodeBase64(root, "salt");
    }

    private static byte[] decodeVerifier(JsonNode root) {
        byte[] verifier = decodeBase64(root, "verifier");
        if (verifier.length != VERIFIER_BYTES) {
            throw new IllegalStateException("BREAK_GLASS_CREDENTIAL_FILE verifier 必须为 32 字节");
        }
        return verifier;
    }

    private static byte[] decodeBase64(JsonNode root, String field) {
        String raw = requiredText(root, field);
        try {
            return Base64.getDecoder().decode(raw);
        } catch (IllegalArgumentException ex) {
            throw new IllegalStateException("BREAK_GLASS_CREDENTIAL_FILE 字段不是合法 base64: " + field);
        }
    }
}
