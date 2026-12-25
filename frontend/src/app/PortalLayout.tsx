import {
  Alert,
  Breadcrumb,
  Button,
  Flex,
  Layout,
  Space,
  Tag,
  Typography,
  message,
  theme,
} from "antd";
import type { CSSProperties } from "react";
import { Link, NavLink, Outlet, useLocation } from "react-router-dom";
import { PortalUnauthorizedError } from "../shared/api/errors";
import { formatDateTime } from "../shared/format";
import { usePortal } from "../shared/portal/PortalContext";
import type { RoleId } from "../shared/portal/catalog";

const { Header, Sider, Content } = Layout;

const NAV_ITEMS = [
  { key: "/devices", label: "设备资产" },
  { key: "/compliance-results", label: "检测结果" },
  { key: "/actions", label: "处置状态" },
  { key: "/alerts", label: "告警中心" },
  { key: "/rules", label: "规则治理" },
  { key: "/policies", label: "策略管理" },
  { key: "/configs", label: "配置版本" },
  { key: "/lists", label: "名单管理" },
  { key: "/federation", label: "区域态势" },
  { key: "/autonomy", label: "自治对账" },
  { key: "/audit", label: "审计查询" },
  { key: "/reports", label: "报表订阅" },
  { key: "/access", label: "用户权限" },
  { key: "/datasources", label: "数据源任务" },
  { key: "/settings", label: "系统设置" },
  { key: "/runtime", label: "M1 运行验证" },
];

const PAGE_TITLES: Record<string, string> = {
  "/devices": "设备资产",
  "/compliance-results": "检测结果",
  "/actions": "处置状态",
  "/alerts": "告警中心",
  "/rules": "规则治理",
  "/policies": "策略管理",
  "/configs": "配置版本管理",
  "/lists": "名单管理",
  "/federation": "区域态势",
  "/autonomy": "自治对账",
  "/audit": "审计查询",
  "/reports": "报表订阅",
  "/access": "用户与权限管理",
  "/datasources": "数据源与采集任务",
  "/settings": "系统设置",
  "/runtime": "M1 运行验证",
};

export default function PortalLayout() {
  const {
    authStatus,
    session,
    isDevIdentity,
    tenant,
    region,
    role,
    tenants,
    regions,
    roles,
    setTenant,
    setRegion,
    setRole,
    refreshSession,
    refreshPending,
    logout,
    logoutPending,
  } = usePortal();
  const { token } = theme.useToken();
  const location = useLocation();
  const pageTitle = PAGE_TITLES[location.pathname] ?? "门户";
  const headerTextStyle = { color: token.colorTextLightSolid };
  const selectStyle: CSSProperties = {
    height: 32,
    padding: "0 8px",
    color: token.colorText,
    background: token.colorBgContainer,
    border: `1px solid ${token.colorBorder}`,
    borderRadius: token.borderRadius,
  };
  const oidcSession = authStatus === "authenticated";

  const handleRegionChange = (nextRegionId: string) => {
    void setRegion(nextRegionId).catch((error: unknown) => {
      message.error(error instanceof Error ? error.message : "切换区域失败");
    });
  };

  const handleRefresh = async () => {
    try {
      await refreshSession();
      message.success("会话已刷新");
    } catch (error) {
      if (error instanceof PortalUnauthorizedError) {
        return;
      }
      message.error(error instanceof Error ? error.message : "会话刷新失败");
    }
  };

  const handleLogout = async () => {
    try {
      await logout();
    } catch (error) {
      message.error(error instanceof Error ? error.message : "退出登录失败");
    }
  };

  return (
    <Layout style={{ minHeight: "100vh" }}>
      <Header>
        <a className="skip-link" href="#main-content">
          跳到主内容
        </a>
        <Flex justify="space-between" align="center" gap={16} wrap>
          <Typography.Title level={1} style={{ ...headerTextStyle, fontSize: 18, margin: 0 }}>
            终端合规治理平台
          </Typography.Title>
          <Space wrap size={12}>
            {isDevIdentity ? (
              <>
                <Tag color="blue">本地开发身份（非生产）</Tag>
                <Flex align="center" gap={4}>
                  <label htmlFor="tenant-switch" style={headerTextStyle}>
                    租户
                  </label>
                  <select
                    id="tenant-switch"
                    value={tenant.id}
                    onChange={(event) => setTenant(event.target.value)}
                    style={{ ...selectStyle, width: 150 }}
                  >
                    {tenants.map((item) => (
                      <option key={item.id} value={item.id}>
                        {item.name}
                      </option>
                    ))}
                  </select>
                </Flex>
                <Flex align="center" gap={4}>
                  <label htmlFor="region-switch" style={headerTextStyle}>
                    区域
                  </label>
                  <select
                    id="region-switch"
                    value={region.id}
                    onChange={(event) => handleRegionChange(event.target.value)}
                    style={{ ...selectStyle, width: 150 }}
                  >
                    {regions.map((item) => (
                      <option key={item.id} value={item.id}>
                        {item.name}
                      </option>
                    ))}
                  </select>
                </Flex>
                <Flex align="center" gap={4}>
                  <label htmlFor="role-switch" style={headerTextStyle}>
                    身份
                  </label>
                  <select
                    id="role-switch"
                    value={role.id}
                    onChange={(event) => setRole(event.target.value as RoleId)}
                    style={{ ...selectStyle, width: 130 }}
                  >
                    {roles.map((item) => (
                      <option key={item.id} value={item.id}>
                        {item.name}
                      </option>
                    ))}
                  </select>
                </Flex>
              </>
            ) : (
              <>
                <Space size={4} wrap>
                  <span style={headerTextStyle}>租户：{tenant.name}</span>
                  <Tag>{tenant.id}</Tag>
                </Space>
                <Flex align="center" gap={4}>
                  <label htmlFor="region-switch" style={headerTextStyle}>
                    区域
                  </label>
                  <select
                    id="region-switch"
                    value={region.id}
                    onChange={(event) => handleRegionChange(event.target.value)}
                    style={{ ...selectStyle, width: 180 }}
                  >
                    {regions.map((item) => (
                      <option key={item.id} value={item.id}>
                        {item.name}
                      </option>
                    ))}
                  </select>
                </Flex>
                <Space size={4} wrap>
                  <Tag color="blue">角色：{role.name}</Tag>
                  {session ? (
                    <Tag color={session.mfaVerified ? "green" : "red"}>
                      MFA {session.mfaVerified ? "已验证" : "未验证"}
                    </Tag>
                  ) : null}
                </Space>
                {oidcSession && session ? (
                  <>
                    <Button size="small" loading={refreshPending} onClick={() => void handleRefresh()}>
                      刷新会话
                    </Button>
                    <Button
                      size="small"
                      danger
                      loading={logoutPending}
                      onClick={() => void handleLogout()}
                    >
                      退出登录
                    </Button>
                  </>
                ) : null}
              </>
            )}
          </Space>
        </Flex>
      </Header>
      <Layout>
        <Sider width={208} theme="dark">
          <nav aria-label="主导航" style={{ paddingTop: 8 }}>
            {NAV_ITEMS.map((item) => (
              <NavLink
                key={item.key}
                to={item.key}
                style={({ isActive }) => ({
                  display: "block",
                  padding: "10px 24px",
                  color: token.colorTextLightSolid,
                  background: isActive ? token.colorPrimary : "transparent",
                  textDecoration: "none",
                })}
              >
                {item.label}
              </NavLink>
            ))}
          </nav>
        </Sider>
        <Content id="main-content" tabIndex={-1} style={{ padding: 24 }}>
          <Space direction="vertical" size={16} style={{ width: "100%" }}>
            <Breadcrumb
              items={[
                { title: <Link to="/devices">首页</Link> },
                { title: tenant.name },
                { title: region.name },
                { title: pageTitle },
              ]}
            />
            <Alert
              type="info"
              showIcon
              message={
                <Space wrap size={8}>
                  <span>
                    数据范围：{tenant.name} / {region.name}
                  </span>
                  <Tag>tenant_id={tenant.id}</Tag>
                  <Tag>region_id={region.id}</Tag>
                  {isDevIdentity ? <Tag color="blue">DEV 测试身份头</Tag> : null}
                </Space>
              }
              description={
                isDevIdentity
                  ? `当前身份：${role.name}。本地开发模式使用测试身份请求头，仅限本地/测试环境；生产构建不会启用该选择器。切换租户或区域后标题、面包屑与本数据范围提示会同步更新，且不保留上一区域数据。`
                  : session
                    ? `当前身份由服务端 OIDC 会话派生：用户 ${session.userId}，角色 ${session.roles.join("、")}。前端不保存令牌，写操作携带双提交 CSRF 令牌；会话绝对过期 ${formatDateTime(session.absoluteExpiresAt)}，空闲过期 ${formatDateTime(session.idleExpiresAt)}。切换区域会在会话授权范围内校验。`
                    : "当前身份由服务端会话派生。"
              }
            />
            <Outlet />
          </Space>
        </Content>
      </Layout>
    </Layout>
  );
}
