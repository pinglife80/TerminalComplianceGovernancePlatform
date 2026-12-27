import { Component, type ErrorInfo, type ReactNode } from "react";
import { tr } from "../portal/text";
import { currentTraceId, reportFrontendError } from "../observability/rum";

interface PageErrorBoundaryProps {
  children: ReactNode;
  resetKey?: string;
}

interface PageErrorBoundaryState {
  error: unknown;
  hasError: boolean;
  traceId: string;
}

/**
 * 页面级错误边界（STD-FE-001 §6）：捕获懒加载失败与渲染异常，
 * 仅降级当前模块，提供重试/返回首页与 traceId 复制入口，不展示堆栈或内部地址。
 */
export class PageErrorBoundary extends Component<
  PageErrorBoundaryProps,
  PageErrorBoundaryState
> {
  state: PageErrorBoundaryState = {
    error: null,
    hasError: false,
    traceId: "",
  };

  static getDerivedStateFromError(error: unknown): Partial<PageErrorBoundaryState> {
    return { error, hasError: true };
  }

  componentDidCatch(error: unknown, _info: ErrorInfo): void {
    const traceId = reportFrontendError(error, "error-boundary");
    this.setState({ traceId });
  }

  componentDidUpdate(previousProps: PageErrorBoundaryProps): void {
    if (previousProps.resetKey !== this.props.resetKey && this.state.hasError) {
      this.setState({ error: null, hasError: false, traceId: "" });
    }
  }

  private handleRetry = () => {
    this.setState({ error: null, hasError: false, traceId: "" });
  };

  private handleCopy = () => {
    const traceId = this.state.traceId || currentTraceId();
    if (typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
      void navigator.clipboard.writeText(traceId).catch(() => undefined);
    }
  };

  render() {
    if (!this.state.hasError) {
      return this.props.children;
    }
    const traceId = this.state.traceId || currentTraceId();
    const reason = tr("页面模块渲染或加载失败");
    return (
      <div className="page-error-boundary" role="alert" aria-live="assertive">
        <h2>{tr("页面加载失败")}</h2>
        <p>
          {tr("当前页面模块发生异常或资源加载失败，其他页面不受影响。可重试或返回设备资产首页。")}
        </p>
        <p className="page-error-reason">{reason}</p>
        <p className="page-error-trace">
          <span aria-hidden="true">{tr("错误码：PAGE_RENDER_ERROR")}</span>
          <code translate="no">{`traceId: ${traceId}`}</code>
          <button
            type="button"
            className="link-button"
            onClick={this.handleCopy}
            aria-label={tr("复制 traceId")}
          >
            {tr("复制 traceId")}
          </button>
        </p>
        <div className="page-error-actions">
          <button type="button" className="primary-button" onClick={this.handleRetry}>
            {tr("重试")}
          </button>
          <a className="link-button" href="/devices">
            {tr("返回首页")}
          </a>
        </div>
      </div>
    );
  }
}
