import { tr } from "../portal/text";
import { Alert, Button, Empty, Result, Skeleton, Space, Typography } from "antd";
import type { ReactNode } from "react";
import { PortalForbiddenError, PortalTimeoutError } from "../api/errors";

export function PageLoading({ label }: { label: string }) {
  return (
    <div role="status" aria-live="polite">
      <Typography.Text type="secondary">{label}</Typography.Text>
      <Skeleton active paragraph={{ rows: 6 }} />
    </div>
  );
}

export function ForbiddenState({ title }: { title: string }) {
  return (
    <Result
      status="403"
      title={title}
      subTitle={tr("当前身份缺少该页面所需权限。前端权限仅改善体验，服务端仍是唯一的授权边界。")}
    />
  );
}

export function TimeoutState({ onRetry }: { onRetry: () => void }) {
  return (
    <Result
      status="warning"
      title={tr("请求超时")}
      subTitle={tr("BFF 在约定时限内未返回，可能是区域边缘节点不可达。已保留当前筛选条件，可安全重试。")}
      extra={
        <Button type="primary" onClick={onRetry}>
          {tr("重试")}</Button>
      }
    />
  );
}

export function ErrorState({ onRetry }: { onRetry: () => void }) {
  return (
    <Result
      status="error"
      title={tr("页面加载失败")}
      subTitle={tr("BFF 返回了未预期的错误。请重试；若持续失败，请携带 traceId 联系平台管理员。")}
      extra={
        <Button type="primary" onClick={onRetry}>
          {tr("重试")}</Button>
      }
    />
  );
}

export function EmptyState({ title, description }: { title: string; description: string }) {
  return (
    <Empty
      description={
        <Space direction="vertical" size={2}>
          <Typography.Text strong>{title}</Typography.Text>
          <Typography.Text type="secondary">{description}</Typography.Text>
        </Space>
      }
    />
  );
}

export function PartialFailureAlert({
  failedRegions,
  onRetry,
}: {
  failedRegions: string[];
  onRetry: () => void;
}) {
  return (
    <Alert
      type="warning"
      showIcon
      message={tr("部分区域数据加载失败")}
      description={tr("__p0__ 暂时不可达，以下仅展示已成功加载区域的数据。", { p0: failedRegions.join("、") })}
      action={
        <Button size="small" onClick={onRetry}>
          {tr("重试")}</Button>
      }
    />
  );
}

interface AsyncPageProps {
  loading: boolean;
  error: unknown;
  forbidden: boolean;
  forbiddenTitle: string;
  loadingLabel: string;
  empty: boolean;
  emptyTitle: string;
  emptyDescription: string;
  partial: boolean;
  failedRegions: string[];
  onRetry: () => void;
  children: ReactNode;
}

/**
 * 统一承载加载、空数据、无权限、部分失败、超时五种状态。
 */
export function AsyncPage({
  loading,
  error,
  forbidden,
  forbiddenTitle,
  loadingLabel,
  empty,
  emptyTitle,
  emptyDescription,
  partial,
  failedRegions,
  onRetry,
  children,
}: AsyncPageProps) {
  if (forbidden || error instanceof PortalForbiddenError) {
    return <ForbiddenState title={forbiddenTitle} />;
  }
  if (loading) {
    return <PageLoading label={loadingLabel} />;
  }
  if (error instanceof PortalTimeoutError) {
    return <TimeoutState onRetry={onRetry} />;
  }
  if (error) {
    return <ErrorState onRetry={onRetry} />;
  }
  if (empty) {
    return <EmptyState title={emptyTitle} description={emptyDescription} />;
  }
  return (
    <Space direction="vertical" size="middle" style={{ width: "100%" }}>
      {partial ? <PartialFailureAlert failedRegions={failedRegions} onRetry={onRetry} /> : null}
      {children}
    </Space>
  );
}
