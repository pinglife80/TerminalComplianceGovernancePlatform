-- FR-IDN-03/§5.3 设备画像属性：补齐开放端口特征（厂商、型号、OS 类型与版本已在 device 宽表）。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

ALTER TABLE device ADD COLUMN open_ports jsonb;

ALTER TABLE device ADD CONSTRAINT ck_device_open_ports_array
    CHECK (open_ports IS NULL OR jsonb_typeof(open_ports) = 'array');

COMMENT ON COLUMN device.open_ports IS '开放端口画像（0-65535 唯一整数 JSON 数组），来自标准化事件显式字段';
