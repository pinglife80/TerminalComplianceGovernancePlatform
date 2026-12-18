package com.tcgp.controlplane.rule;

import java.util.Arrays;
import java.util.Optional;

/**
 * 规则字段字典。未登记字段一律拒绝保存，算子按字段类型限定适用范围。
 */
public enum RuleField {
    DEVICE_TYPE("device.type", FieldType.STRING),
    DEVICE_AUTHORIZED("device.authorized", FieldType.BOOLEAN),
    DEVICE_ONLINE("device.online", FieldType.BOOLEAN),
    DEVICE_TRUSTED("device.trusted", FieldType.BOOLEAN),
    DEVICE_IP("device.ip", FieldType.IP),
    DEVICE_MAC("device.mac", FieldType.MAC),
    DEVICE_MAC_OUI("device.mac_oui", FieldType.STRING),
    DEVICE_HOSTNAME("device.hostname", FieldType.STRING),
    DEVICE_GROUP("device.group", FieldType.STRING),
    DEVICE_VENDOR("device.vendor", FieldType.STRING),
    DEVICE_OS("device.os", FieldType.STRING),
    EVENT_TYPE("event.type", FieldType.STRING),
    EVENT_BYTES("event.bytes", FieldType.NUMBER),
    EVENT_SRC_IP("event.src_ip", FieldType.IP),
    EVENT_DST_IP("event.dst_ip", FieldType.IP),
    EVENT_DST_PORT("event.dst_port", FieldType.NUMBER),
    EVENT_TIMESTAMP("event.timestamp", FieldType.DATETIME),
    SECURITY_EDR_INSTALLED("security.edr_installed", FieldType.BOOLEAN),
    SECURITY_AV_INSTALLED("security.av_installed", FieldType.BOOLEAN),
    SECURITY_PATCH_LEVEL("security.patch_level", FieldType.STRING),
    USER_NAME("user.name", FieldType.STRING);

    public enum FieldType {
        STRING,
        NUMBER,
        BOOLEAN,
        IP,
        MAC,
        DATETIME
    }

    private final String path;
    private final FieldType type;

    RuleField(String path, FieldType type) {
        this.path = path;
        this.type = type;
    }

    public String path() {
        return path;
    }

    public FieldType type() {
        return type;
    }

    public static Optional<RuleField> fromPath(String path) {
        return Arrays.stream(values()).filter(field -> field.path.equals(path)).findFirst();
    }
}
