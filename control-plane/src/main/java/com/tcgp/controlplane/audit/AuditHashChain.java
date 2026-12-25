package com.tcgp.controlplane.audit;

import com.tcgp.controlplane.security.Role;
import java.io.ByteArrayOutputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.Comparator;
import java.util.HexFormat;
import java.util.Set;
import java.util.stream.Collectors;

/**
 * 审计链哈希：{@code hash = SHA256(prev_hash + canonical(record))}。
 * 规范序列化按固定字段顺序，并对每个字段写入长度前缀，避免分隔符歧义。
 */
public final class AuditHashChain {

    /** 链首记录的前序哈希，32 字节全零。 */
    public static final String GENESIS_HASH = "0".repeat(64);

    private static final HexFormat HEX = HexFormat.of();

    private AuditHashChain() {
    }

    public static String computeHash(AuditRecord record) {
        byte[] canonical = canonicalize(record);
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            digest.update(fromHex(record.prevHash()));
            digest.update(canonical);
            return toHex(digest.digest());
        } catch (NoSuchAlgorithmException ex) {
            throw new IllegalStateException("SHA-256 不可用", ex);
        }
    }

    public static byte[] fromHex(String hex) {
        if (hex == null || hex.length() != 64) {
            throw new IllegalArgumentException("哈希必须为 64 位十六进制字符串");
        }
        return HEX.parseHex(hex);
    }

    public static String toHex(byte[] bytes) {
        return HEX.formatHex(bytes);
    }

    private static byte[] canonicalize(AuditRecord record) {
        try (ByteArrayOutputStream buffer = new ByteArrayOutputStream();
                DataOutputStream out = new DataOutputStream(buffer)) {
            write(out, uuid(record.tenantId()));
            write(out, uuid(record.regionId()));
            write(out, record.chainScope());
            out.writeLong(record.seqNo());
            write(out, record.actor());
            write(out, roles(record.roles()));
            write(out, record.action());
            write(out, record.resource());
            write(out, record.beforeState());
            write(out, record.afterState());
            write(out, record.decision());
            write(out, record.reason());
            write(out, record.requestId());
            write(out, record.userAgent());
            // 兼容 V2 迁移存量记录：仅当新增字段存在时才追加到规范序列化；
            // 新记录一旦写入会话/变更字段，篡改或剥离字段都会导致哈希不匹配。
            if (record.sessionId() != null
                    || (record.changedFields() != null && !record.changedFields().isEmpty())) {
                write(out, record.sessionId());
                out.writeInt(record.changedFields() == null ? 0 : record.changedFields().size());
                if (record.changedFields() != null) {
                    for (String field : record.changedFields()) {
                        write(out, field);
                    }
                }
            }
            write(out, record.at() == null ? null : record.at().toString());
            out.flush();
            return buffer.toByteArray();
        } catch (IOException ex) {
            throw new IllegalStateException("审计记录序列化失败", ex);
        }
    }

    private static void write(DataOutputStream out, String value) throws IOException {
        if (value == null) {
            out.writeInt(-1);
            return;
        }
        byte[] bytes = value.getBytes(StandardCharsets.UTF_8);
        out.writeInt(bytes.length);
        out.write(bytes);
    }

    private static String uuid(java.util.UUID value) {
        return value == null ? null : value.toString();
    }

    private static String roles(Set<Role> roles) {
        if (roles == null || roles.isEmpty()) {
            return "";
        }
        return roles.stream()
                .map(Enum::name)
                .sorted(Comparator.naturalOrder())
                .collect(Collectors.joining(","));
    }
}
