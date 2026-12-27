import { tr } from "../portal/text";
import { Alert, Button, Empty, Result, Space, Typography } from "antd";
import type { ReactNode } from "react";
import {
  PortalForbiddenError,
  PortalTimeoutError,
} from "../api/errors";
import { ApiErrorNotice } from "./ApiErrorNotice";
import { PageLoading } from "./LoadingState";

export { PageLoading };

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
    <ApiErrorNotice
      type="warning"
      title={tr("请求超时")}
      error={new PortalTimeoutError()}
      fallbackMessage={tr(
        "BFF 在约定时限内未返回，可能是区域边缘节点不可达。已保留当前筛选条件，可安全重试。",
      )}
      onRetry={onRetry}
    />
  );
}

export function ErrorState({ onRetry, error }: { onRetry: () => void; error?: unknown }) {
  return (
    <ApiErrorNotice
      title={tr("页面加载失败")}
      error={error}
      fallbackMessage={tr(
        "BFF 返回了未预期的错误。请重试；若持续失败，请携带 traceId 联系平台管理员。",
      )}
      onRetry={onRetry}
    />
  );
}

export function EmptyState({ title, description }: { title: string; description: string }) {
  return (
    <Empty
      description={
        <Space orientation="vertical" size={2}>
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
      title={tr("部分区域数据加载失败")}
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
  errorContent?: ReactNode;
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
  errorContent,
  children,
}: AsyncPageProps) {
  if (forbidden) {
    return <ForbiddenState title={forbiddenTitle} />;
  }
  if (loading) {
    return <PageLoading label={loadingLabel} />;
  }
  if (error) {
    if (errorContent !== undefined) {
      return (
        <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
          {errorContent}
        </Space>
      );
    }
    if (error instanceof PortalForbiddenError) {
      return <ForbiddenState title={forbiddenTitle} />;
    }
    if (error instanceof PortalTimeoutError) {
      return <TimeoutState onRetry={onRetry} />;
    }
    return <ErrorState onRetry={onRetry} error={error} />;
  }
  if (empty) {
    return <EmptyState title={emptyTitle} description={emptyDescription} />;
  }
  return (
    <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
      {partial ? <PartialFailureAlert failedRegions={failedRegions} onRetry={onRetry} /> : null}
      {children}
    </Space>
  );
}
