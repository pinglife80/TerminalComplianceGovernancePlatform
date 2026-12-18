import { Flex, Space, Tag, Typography } from "antd";
import type { ReactNode } from "react";
import { usePortal } from "../portal/PortalContext";

interface PageHeaderProps {
  title: string;
  description: ReactNode;
  extra?: ReactNode;
}

export function PageHeader({ title, description, extra }: PageHeaderProps) {
  const { region } = usePortal();
  return (
    <Flex justify="space-between" align="flex-start" gap={16} wrap>
      <div>
        <Space size={8} align="center" wrap>
          <Typography.Title level={2} style={{ margin: 0 }}>
            {title}
          </Typography.Title>
          <Tag color="blue">{region.name}</Tag>
        </Space>
        <Typography.Paragraph type="secondary" style={{ margin: "4px 0 0" }}>
          {description}
        </Typography.Paragraph>
      </div>
      {extra ? <Space wrap>{extra}</Space> : null}
    </Flex>
  );
}
