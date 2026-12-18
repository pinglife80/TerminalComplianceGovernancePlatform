import {
  Alert,
  Breadcrumb,
  Flex,
  Layout,
  Menu,
  Select,
  Space,
  Tag,
  Typography,
  theme,
} from "antd";
import { Link, Outlet, useLocation, useNavigate, useSearchParams } from "react-router-dom";
import {
  PAGE_STATE_OPTIONS,
  parsePageState,
  type PageState,
} from "../shared/api/bffClient";
import { usePortal } from "../shared/portal/PortalContext";
import type { RoleId } from "../shared/portal/catalog";

const { Header, Sider, Content } = Layout;

const NAV_ITEMS = [
  { key: "/devices", label: "设备资产" },
  { key: "/compliance-results", label: "检测结果" },
  { key: "/actions", label: "处置状态" },
];

const PAGE_TITLES: Record<string, string> = {
  "/devices": "设备资产",
  "/compliance-results": "检测结果",
  "/actions": "处置状态",
};

export default function PortalLayout() {
  const { tenant, region, role, tenants, regions, roles, setTenant, setRegion, setRole } =
    usePortal();
  const { token } = theme.useToken();
  const location = useLocation();
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();

  const pageState = parsePageState(searchParams.get("state"));
  const pageTitle = PAGE_TITLES[location.pathname] ?? "门户";
  const headerTextStyle = { color: token.colorTextLightSolid };

  const handleStateChange = (value: PageState) => {
    setSearchParams(
      (previous) => {
        const next = new URLSearchParams(previous);
        if (value === "normal") {
          next.delete("state");
        } else {
          next.set("state", value);
        }
        return next;
      },
      { replace: true },
    );
  };

  const handleNavigate = (pathname: string) => {
    const preservedState = searchParams.get("state");
    navigate({
      pathname,
      search: preservedState ? `?state=${encodeURIComponent(preservedState)}` : "",
    });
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
              <Select
                id="tenant-switch"
                value={tenant.id}
                options={tenants.map((item) => ({ value: item.id, label: item.name }))}
                onChange={setTenant}
                style={{ width: 150 }}
                popupMatchSelectWidth={false}
              />
            </Flex>
            <Flex align="center" gap={4}>
              <label htmlFor="region-switch" style={headerTextStyle}>
                区域
              </label>
              <Select
                id="region-switch"
                value={region.id}
                options={regions.map((item) => ({ value: item.id, label: item.name }))}
                onChange={setRegion}
                style={{ width: 150 }}
                popupMatchSelectWidth={false}
              />
            </Flex>
            <Flex align="center" gap={4}>
              <label htmlFor="role-switch" style={headerTextStyle}>
                身份
              </label>
              <Select<RoleId>
                id="role-switch"
                value={role.id}
                options={roles.map((item) => ({ value: item.id, label: item.name }))}
                onChange={setRole}
                style={{ width: 130 }}
                popupMatchSelectWidth={false}
              />
            </Flex>
            <Flex align="center" gap={4}>
              <label htmlFor="state-switch" style={headerTextStyle}>
                状态演示
              </label>
              <Select<PageState>
                id="state-switch"
                value={pageState}
                options={PAGE_STATE_OPTIONS.map((option) => ({ ...option }))}
                onChange={handleStateChange}
                style={{ width: 110 }}
                popupMatchSelectWidth={false}
              />
            </Flex>
          </Space>
        </Flex>
      </Header>
      <Layout>
        <Sider width={208} theme="dark" breakpoint="lg" collapsedWidth={64}>
          <nav aria-label="主导航">
            <Menu
              theme="dark"
              mode="inline"
              selectedKeys={[location.pathname]}
              items={NAV_ITEMS}
              onClick={({ key }) => handleNavigate(key)}
            />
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
