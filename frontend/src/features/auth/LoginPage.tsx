import { Alert, Button, Card, Result, Space, Tag, Typography, theme } from "antd";
import { useState } from "react";
import { startOidcLogin } from "../../shared/api/bffClient";
import {
  PortalApiError,
  PortalTimeoutError,
  PortalUnauthorizedError,
  PortalUnavailableError,
  errorMessage,
  hasApiDetail,
} from "../../shared/api/errors";
import { PageLoading } from "../../shared/components/AsyncStates";
import { usePortal } from "../../shared/portal/PortalContext";

interface LoginFailure {
  type: "error" | "warning";
  title: string;
  description: string;
  traceId?: string;
}

function loginFailureOf(error: unknown): LoginFailure {
  if (error instanceof PortalTimeoutError) {
    return {
      type: "warning",
      title: "登录请求超时",
      description: "认证入口在约定时限内未返回，请检查网络或稍后重试。",
    };
  }
  if (error instanceof PortalUnauthorizedError) {
    return {
      type: "error",
      title: "登录被拒绝（401）",
      description: errorMessage(
        error,
        "IdP 未通过认证或拒绝访问，请确认账号已授权且满足 MFA 要求后重试。",
      ),
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalUnavailableError) {
    return {
      type: "warning",
      title: hasApiDetail(error, "oidc_disabled") ? "OIDC 认证未启用（503）" : "认证依赖暂时不可用（503）",
      description: errorMessage(
        error,
        "认证服务或 IdP 暂时不可用，请稍后重试或联系平台管理员。",
      ),
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalApiError) {
    return {
      type: "error",
      title: `登录失败（HTTP ${error.status}）`,
      description: errorMessage(error, "登录入口返回了未预期的错误，请稍后重试。"),
      traceId: error.traceId,
    };
  }
  return {
    type: "error",
    title: "登录失败",
    description: errorMessage(error, "登录入口返回了未预期的错误，请稍后重试。"),
  };
}

export default function LoginPage() {
  const { authStatus, authMessage, authError, retryAuth } = usePortal();
  const { token } = theme.useToken();
  const [loginPending, setLoginPending] = useState(false);
  const [loginFailure, setLoginFailure] = useState<LoginFailure | null>(null);

  const handleLogin = async () => {
    setLoginPending(true);
    setLoginFailure(null);
    try {
      await startOidcLogin();
    } catch (error) {
      setLoginFailure(loginFailureOf(error));
    } finally {
      setLoginPending(false);
    }
  };

  if (authStatus === "checking") {
    return (
      <main style={{ maxWidth: 720, margin: "48px auto", padding: "0 24px" }}>
        <PageLoading label="正在检查登录会话…" />
      </main>
    );
  }

  const resultOfStatus = () => {
    if (authStatus === "disabled") {
      return (
        <Result
          status="warning"
          title="OIDC 认证未启用（503）"
          subTitle={
            <Space direction="vertical" size={4}>
              <span>
                {authMessage ?? "控制面尚未启用 OIDC 认证。"}
              </span>
              <span>生产构建不会启用本地测试身份选择器；请由管理员配置 AUTH_OIDC_* 后重试。</span>
            </Space>
          }
          extra={
            <Button type="primary" onClick={retryAuth}>
              重新检查
            </Button>
          }
        />
      );
    }
    if (authStatus === "unavailable") {
      return (
        <Result
          status="warning"
          title="认证依赖暂时不可用（503）"
          subTitle={
            <Space direction="vertical" size={4}>
              <span>
                {authMessage ?? "会话接口或 IdP 暂时不可用，请稍后重试。"}
              </span>
              <span>页面不会自动降级为测试身份，请确认 IdP 与会话服务可用后重试。</span>
            </Space>
          }
          extra={
            <Button type="primary" onClick={retryAuth}>
              重试检查
            </Button>
          }
        />
      );
    }
    if (authStatus === "error") {
      const traceId = authError instanceof PortalApiError ? authError.traceId : undefined;
      return (
        <Result
          status="error"
          title="无法确认登录会话"
          subTitle={
            <Space direction="vertical" size={4}>
              <span>{errorMessage(authError, "会话查询失败，请稍后重试。")}</span>
              {traceId ? <Typography.Text code>traceId: {traceId}</Typography.Text> : null}
            </Space>
          }
          extra={
            <Button type="primary" onClick={retryAuth}>
              重试检查
            </Button>
          }
        />
      );
    }
    return (
      <Result
        status="403"
        title="未登录或会话已过期"
        subTitle={
          authMessage ??
          "请使用企业身份提供商登录。登录失败可能由 IdP 拒绝、缺少授权组或 MFA 未完成导致；登录与拒绝事件均写入审计。"
        }
        extra={
          <Space direction="vertical" size={12}>
            <Button type="primary" loading={loginPending} onClick={() => void handleLogin()}>
              使用 OIDC 登录
            </Button>
            <Typography.Text type="secondary">
              登录会话由 HttpOnly Cookie 维持，前端不保存令牌；写请求自动携带双提交 CSRF 令牌。
            </Typography.Text>
          </Space>
        }
      />
    );
  };

  return (
    <main style={{ minHeight: "100vh", background: token.colorBgLayout, padding: "48px 16px" }}>
      <Card style={{ maxWidth: 720, margin: "0 auto" }}>
        <Space direction="vertical" size="middle" style={{ width: "100%" }}>
          <Space direction="vertical" size={4}>
            <Typography.Title level={1} style={{ margin: 0, fontSize: 24 }}>
              终端合规治理平台
            </Typography.Title>
            <Space size={8} wrap>
              <Tag color="blue">统一身份认证</Tag>
              <Typography.Text type="secondary">OIDC Authorization Code + PKCE</Typography.Text>
            </Space>
          </Space>
          {loginFailure ? (
            <Alert
              type={loginFailure.type}
              showIcon
              message={loginFailure.title}
              description={
                <Space direction="vertical" size={2}>
                  <span>{loginFailure.description}</span>
                  {loginFailure.traceId ? (
                    <Typography.Text code>traceId: {loginFailure.traceId}</Typography.Text>
                  ) : null}
                </Space>
              }
            />
          ) : null}
          {resultOfStatus()}
        </Space>
      </Card>
    </main>
  );
}
