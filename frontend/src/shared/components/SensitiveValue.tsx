import { App, Button, Space, Tag, Typography } from "antd";
import { useState } from "react";

interface SensitiveValueProps {
  label: string;
  masked: string;
  canReveal: boolean;
  permission: string;
  onReveal: () => Promise<{ value: string; auditRecorded: boolean }>;
  onNotice?: (notice: string) => void;
}

/**
 * L3 敏感字段默认脱敏。查看明文必须显式确认，且由 BFF 记录审计事件。
 */
export function SensitiveValue({
  label,
  masked,
  canReveal,
  permission,
  onReveal,
  onNotice,
}: SensitiveValueProps) {
  const { modal, message } = App.useApp();
  const [plainValue, setPlainValue] = useState<string | null>(null);
  const [auditRecorded, setAuditRecorded] = useState(false);
  const [revealing, setRevealing] = useState(false);

  const confirmReveal = () => {
    modal.confirm({
      title: `查看${label}明文`,
      content: `该字段属于 L3 敏感数据。确认后将请求 BFF 返回明文并写入审计事件；审计是否落盘以服务端响应为准。操作人、时间、设备摘要与来源 IP 会被留痕。`,
      okText: "确认查看",
      okButtonProps: { danger: true },
      cancelText: "取消",
      onOk: async () => {
        setRevealing(true);
        try {
          const result = await onReveal();
          setPlainValue(result.value);
          setAuditRecorded(result.auditRecorded);
          const notice = result.auditRecorded
            ? `已查看${label}明文，审计事件已记录`
            : `已查看${label}明文，审计待确认，尚未确认落盘`;
          if (result.auditRecorded) {
            message.success(notice);
          } else {
            message.warning(notice);
          }
          onNotice?.(notice);
        } catch (error) {
          const reason = error instanceof Error && error.message ? error.message : "请稍后重试";
          message.error(`${label}明文获取失败：${reason}`);
        } finally {
          setRevealing(false);
        }
      },
    });
  };

  if (!canReveal) {
    return (
      <Space size={4} wrap>
        <Typography.Text>{masked}</Typography.Text>
        <Typography.Text type="secondary" italic>
          已脱敏
        </Typography.Text>
        <Button
          type="link"
          size="small"
          disabled
          title={`需要 ${permission} 权限，且查看会记录审计`}
        >
          查看明文
        </Button>
      </Space>
    );
  }

  return (
    <Space size={4} wrap>
      <Typography.Text>{plainValue ?? masked}</Typography.Text>
      {plainValue ? (
        <Tag color={auditRecorded ? "orange" : "gold"}>
          {auditRecorded ? "明文 · 审计已记录" : "明文 · 审计待确认"}
        </Tag>
      ) : (
        <>
          <Typography.Text type="secondary" italic>
            已脱敏
          </Typography.Text>
          <Button
            type="link"
            size="small"
            loading={revealing}
            onClick={confirmReveal}
            aria-label={`查看明文：${label}`}
          >
            查看明文
          </Button>
        </>
      )}
    </Space>
  );
}
