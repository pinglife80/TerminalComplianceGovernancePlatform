import { App, Button, Space, Tag, Typography } from "antd";
import { useState } from "react";

interface SensitiveValueProps {
  label: string;
  masked: string;
  canReveal: boolean;
  permission: string;
  onReveal: () => Promise<string>;
  onAudited?: (notice: string) => void;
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
  onAudited,
}: SensitiveValueProps) {
  const { modal, message } = App.useApp();
  const [plainValue, setPlainValue] = useState<string | null>(null);
  const [revealing, setRevealing] = useState(false);

  const confirmReveal = () => {
    modal.confirm({
      title: `查看${label}明文`,
      content: `该字段属于 L3 敏感数据。确认后将请求 BFF 返回明文，并记录审计事件。操作人、时间、设备摘要与来源 IP 会被留痕。`,
      okText: "确认查看",
      okButtonProps: { danger: true },
      cancelText: "取消",
      onOk: async () => {
        setRevealing(true);
        try {
          const value = await onReveal();
          setPlainValue(value);
          message.success(`${label}明文已展示，审计事件已记录`);
          onAudited?.(`已查看${label}明文，审计事件已记录`);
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
        <Tag color="orange">明文 · 审计已记录</Tag>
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
            aria-label={`查看${label}明文`}
          >
            查看明文
          </Button>
        </>
      )}
    </Space>
  );
}
