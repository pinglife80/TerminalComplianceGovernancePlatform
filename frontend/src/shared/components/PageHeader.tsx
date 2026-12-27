import { Flex, Space, Tag, Typography } from "antd";
import { useLocation } from "react-router-dom";
import { SavedViewBar } from "./SavedViewBar";
import type { ReactNode } from "react";
import { useAppearance } from "../portal/AppearanceContext";
import { usePortal } from "../portal/PortalContext";

interface PageHeaderProps {
  title?: string;
  titleKey?: string;
  description: ReactNode;
  extra?: ReactNode;
}

export function PageHeader({ title, titleKey, description, extra }: PageHeaderProps) {
  const { region } = usePortal();
  const { t } = useAppearance();
  const location = useLocation();
  const resolvedTitle = titleKey ? t(titleKey) : title;
  return (
    <Space orientation="vertical" size={8} style={{ width: "100%" }}>
    <Flex justify="space-between" align="flex-start" gap={16} wrap>
      <div>
        <Space size={8} align="center" wrap>
          <Typography.Title level={2} style={{ margin: 0 }}>
            {resolvedTitle}
          </Typography.Title>
          <Tag color="blue">{region.name}</Tag>
        </Space>
        <Typography.Paragraph type="secondary" style={{ margin: "4px 0 0" }}>
          {description}
        </Typography.Paragraph>
      </div>
      {extra ? <Space wrap>{extra}</Space> : null}
    </Flex>
    <SavedViewBar key={location.pathname} pageKey={location.pathname.replace(/^\//, "") || "root"} />
    </Space>
  );
}
