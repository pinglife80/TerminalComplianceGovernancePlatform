import {
  Alert,
  Breadcrumb,
  Flex,
  Layout,
  Space,
  Tag,
  Typography,
  theme,
} from "antd";
import type { CSSProperties } from "react";
import { Link, NavLink, Outlet, useLocation } from "react-router-dom";
import { usePortal } from "../shared/portal/PortalContext";
import type { RoleId } from "../shared/portal/catalog";

const { Header, Sider, Content } = Layout;

const NAV_ITEMS = [
  { key: "/devices", label: "设备资产" },
  { key: "/compliance-results", label: "检测结果" },
  { key: "/actions", label: "处置状态" },
  { key: "/rules", label: "规则治理" },
  { key: "/audit", label: "审计查询" },
  { key: "/runtime", label: "M1 运行验证" },
];

const PAGE_TITLES: Record<string, string> = {
  "/devices": "设备资产",
  "/compliance-results": "检测结果",
  "/actions": "处置状态",
  "/rules": "规则治理",
  "/audit": "审计查询",
  "/runtime": "M1 运行验证",
};

export default function PortalLayout() {
  const { tenant, region, role, tenants, regions, roles, setTenant, setRegion, setRole } =
    usePortal();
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
                onChange={(event) => setRegion(event.target.value)}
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
                </Space>
              }
              description={`当前身份：${role.name}。前端权限仅控制展示，切换租户或区域后标题、面包屑与本数据范围提示会同步更新，且不保留上一区域数据。`}
            />
            <Outlet />
          </Space>
        </Content>
      </Layout>
    </Layout>
  );
}
