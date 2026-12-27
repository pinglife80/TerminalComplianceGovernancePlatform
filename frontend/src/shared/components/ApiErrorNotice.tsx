import { tr } from "../portal/text";
import { Alert, Button, Space, Typography } from "antd";
import { useState, type ReactNode } from "react";
import {
  PortalApiError,
  PortalConflictError,
  PortalForbiddenError,
  PortalTimeoutError,
  PortalUnauthorizedError,
  PortalUnavailableError,
  PortalValidationError,
} from "../api/errors";
import {
  currentTraceId,
  reportFrontendError,
  sanitizeForRum,
} from "../observability/rum";

export interface ApiErrorInfo {
  code: string;
  message: string;
  nextStep: string;
  traceId: string;
  status?: number;
}

function errorCodeOf(error: unknown): string {
  if (error instanceof PortalApiError) {
    return error.code ?? `HTTP_${error.status}`;
  }
  if (error instanceof PortalTimeoutError) {
    return "TIMEOUT";
  }
  return "PORTAL_ERROR";
}

function nextStepOf(error: unknown, code: string): string {
  if (error instanceof PortalUnauthorizedError || code === "AUTH_401") {
    return tr("请重新登录；若持续出现，请联系管理员检查会话配置。");
  }
  if (error instanceof PortalForbiddenError || code === "AUTHZ_403") {
    return tr("请确认当前角色具备所需权限或切换授权区域后重试。");
  }
  if (error instanceof PortalConflictError || code === "CONFLICT_409") {
    return tr("数据状态已变化，请刷新后核对最新状态再操作。");
  }
  if (error instanceof PortalValidationError || code === "VAL_422") {
    return tr("请检查输入或筛选条件后重试。");
  }
  if (error instanceof PortalUnavailableError || code === "DEP_503") {
    return tr("依赖服务暂时不可用，请稍后重试或联系平台管理员。");
  }
  if (error instanceof PortalTimeoutError || code === "TIMEOUT") {
    return tr("请检查网络连接或稍后重试。");
  }
  if (error instanceof PortalApiError && error.status === 404) {
    return tr("资源不存在，或对应功能未启用；请联系管理员检查部署配置。");
  }
  return tr("请重试；若持续失败，请携带 traceId 联系平台管理员。");
}

export function describeApiError(
  error: unknown,
  fallbackMessage?: string,
  messageOverride?: string,
): ApiErrorInfo {
  const traceId =
    error instanceof PortalApiError && error.traceId
      ? error.traceId
      : currentTraceId();
  let message = fallbackMessage ?? tr("请求失败，请稍后重试。");
  if (typeof error === "string" && error.trim()) {
    message = sanitizeForRum(error, 240);
  } else if (error instanceof Error && error.message) {
    message = sanitizeForRum(error.message, 240) || message;
  }
  if (messageOverride?.trim()) {
    message = messageOverride;
  }
  const code = errorCodeOf(error);
  return {
    code,
    message,
    nextStep: nextStepOf(error, code),
    traceId,
    status: error instanceof PortalApiError ? error.status : undefined,
  };
}

async function copyToClipboard(text: string): Promise<boolean> {
  try {
    if (typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // 继续尝试降级方案。
  }
  try {
    if (typeof document === "undefined") {
      return false;
    }
    const textarea = document.createElement("textarea");
    textarea.value = text;
    textarea.setAttribute("readonly", "");
    textarea.style.position = "fixed";
    textarea.style.opacity = "0";
    document.body.appendChild(textarea);
    textarea.select();
    const ok = document.execCommand?.("copy") ?? false;
    textarea.remove();
    return ok;
  } catch {
    return false;
  }
}

interface ApiErrorNoticeProps {
  error?: unknown;
  title?: string;
  type?: "error" | "warning";
  onRetry?: () => void;
  retryLabel?: string;
  fallbackMessage?: string;
  messageOverride?: string;
  action?: ReactNode;
  compact?: boolean;
}

/**
 * 统一错误提示（STD-FE-001 §5.5）：展示错误码、可读原因、下一步建议与 traceId 复制入口；
 * 不展示堆栈或内部地址，并通过 aria-live 通知辅助技术。
 */
export function ApiErrorNotice({
  error,
  title,
  type = "error",
  onRetry,
  retryLabel,
  fallbackMessage,
  messageOverride,
  action,
  compact = false,
}: ApiErrorNoticeProps) {
  const info = describeApiError(error, fallbackMessage, messageOverride);
  const [copied, setCopied] = useState(false);
  const [copyFailed, setCopyFailed] = useState(false);

  const handleCopy = async () => {
    const ok = await copyToClipboard(info.traceId);
    setCopied(ok);
    setCopyFailed(!ok);
    if (!ok) {
      reportFrontendError(new Error(tr("复制 traceId 失败")), "clipboard");
    }
  };

  return (
    <div role={type === "error" ? "alert" : "status"} aria-live="assertive">
      <Alert
        type={type}
        role="none"
        showIcon
        title={title ?? tr("操作失败")}
        description={
          <Space orientation="vertical" size={compact ? 2 : 4} style={{ width: "100%" }}>
            <span>{info.message}</span>
            <Space size={8} wrap>
              <Typography.Text code>{`错误码：${info.code}`}</Typography.Text>
              <Typography.Text code translate="no">{`traceId: ${info.traceId}`}</Typography.Text>
              <Button
                size="small"
                type="link"
                onClick={() => void handleCopy()}
                aria-label={tr("复制 traceId")}
              >
                {copied ? tr("已复制 traceId") : tr("复制 traceId")}
              </Button>
              {copyFailed ? (
                <Typography.Text type="secondary">{tr("复制失败，请手动选择 traceId。")}</Typography.Text>
              ) : null}
            </Space>
            <Typography.Text type="secondary">{`下一步：${info.nextStep}`}</Typography.Text>
            {onRetry || action ? (
              <Space size={8} wrap>
                {onRetry ? (
                  <Button type="primary" size="small" onClick={onRetry}>
                    {retryLabel ?? tr("重试")}
                  </Button>
                ) : null}
                {action}
              </Space>
            ) : null}
          </Space>
        }
      />
    </div>
  );
}
