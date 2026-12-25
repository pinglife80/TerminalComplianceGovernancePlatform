import { tr } from "../shared/portal/text";
import { useQueryClient } from "@tanstack/react-query";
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
import { useAppearance } from "../shared/portal/AppearanceContext";
import { PORTAL_LOCALES, TIMEZONE_OPTIONS, type PortalLocale } from "../shared/portal/i18n";
import { usePortal } from "../shared/portal/PortalContext";
import type { RoleId } from "../shared/portal/catalog";
import { useRealtimeEvents } from "../shared/realtime/useRealtimeEvents";

const { Header, Sider, Content } = Layout;

const NAV_PATHS = [
  "/overview",
  "/devices",
  "/compliance-results",
  "/actions",
  "/alerts",
  "/rules",
  "/policies",
  "/configs",
  "/lists",
  "/federation",
  "/autonomy",
  "/audit",
  "/reports",
  "/models",
  "/access",
  "/datasources",
  "/settings",
  "/runtime",
] as const;

function routeKey(path: string): string {
  return path.replace(/^\//, "");
}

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
  const { t, locale, setLocale, timezone, setTimezone } = useAppearance();
  const queryClient = useQueryClient();
  const { token } = theme.useToken();
  const location = useLocation();
  const pageKey = routeKey(location.pathname);
  const pageTitle = NAV_PATHS.includes(location.pathname as (typeof NAV_PATHS)[number])
    ? t(`page.${pageKey}`)
    : t("app.title");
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
  const realtimeEnabled = authStatus === "authenticated" || authStatus === "dev-headers";
  const realtime = useRealtimeEvents({
    context: { tenantId: tenant.id, regionId: region.id, role: role.id },
    enabled: realtimeEnabled,
    onEvent: (event) => {
      if (event.type === "alert") {
        void queryClient.invalidateQueries({ queryKey: ["alerts"] });
      } else if (event.type === "action") {
        void queryClient.invalidateQueries({ queryKey: ["actions"] });
      } else if (event.type === "node") {
        void queryClient.invalidateQueries({ queryKey: ["nodes"] });
      }
    },
    onFallback: () => {
      // SSE 断线三次后降级为轮询：周期性刷新核心查询，恢复后 SSE 自动接管。
      void queryClient.invalidateQueries({ queryKey: ["alerts"] });
      void queryClient.invalidateQueries({ queryKey: ["actions"] });
    },
  });
  const timezoneOptions = TIMEZONE_OPTIONS.some((option) => option.value === timezone)
    ? TIMEZONE_OPTIONS
    : [...TIMEZONE_OPTIONS, { value: timezone, label: timezone }];
  const noticeBanner = t("notice.banner");

  const handleRegionChange = (nextRegionId: string) => {
    void setRegion(nextRegionId).catch((error: unknown) => {
      message.error(error instanceof Error ? error.message : t("header.regionFailed"));
    });
  };

  const handleRefresh = async () => {
    try {
      await refreshSession();
      message.success(t("header.refreshDone"));
    } catch (error) {
      if (error instanceof PortalUnauthorizedError) {
        return;
      }
      message.error(error instanceof Error ? error.message : t("header.refreshFailed"));
    }
  };

  const handleLogout = async () => {
    try {
      await logout();
    } catch (error) {
      message.error(error instanceof Error ? error.message : t("header.logoutFailed"));
    }
  };

  return (
    <Layout style={{ minHeight: "100vh" }}>
      <Header>
        <a className="skip-link" href="#main-content">
          {t("header.skipToMain")}
        </a>
        <Flex justify="space-between" align="center" gap={16} wrap>
          <Typography.Title level={1} style={{ ...headerTextStyle, fontSize: 18, margin: 0 }}>
            {t("app.title")}
          </Typography.Title>
          <Space wrap size={12}>
            <Flex align="center" gap={4}>
              <label htmlFor="locale-switch" style={headerTextStyle}>
                {t("header.locale")}
              </label>
              <select
                id="locale-switch"
                aria-label={t("header.locale")}
                value={locale}
                onChange={(event) => setLocale(event.target.value as PortalLocale)}
                style={{ ...selectStyle, width: 100 }}
              >
                {PORTAL_LOCALES.map((item) => (
                  <option key={item} value={item}>
                    {item === "zh-CN" ? tr("中文") : "English"}
                  </option>
                ))}
              </select>
            </Flex>
            <Flex align="center" gap={4}>
              <label htmlFor="timezone-switch" style={headerTextStyle}>
                {t("header.timezone")}
              </label>
              <select
                id="timezone-switch"
                aria-label={t("header.timezone")}
                value={timezone}
                onChange={(event) => setTimezone(event.target.value)}
                style={{ ...selectStyle, width: 190 }}
              >
                {timezoneOptions.map((option) => (
                  <option key={option.value} value={option.value}>
                    {option.label}
                  </option>
                ))}
              </select>
            </Flex>
            <Tag
              color={
                realtime.status === "connected"
                  ? "green"
                  : realtime.status === "polling"
                    ? "orange"
                    : "blue"
              }
              title={`${t("realtime.label")}: ${realtime.status} / events=${realtime.eventCount}`}
            >
              {t(`realtime.${realtime.status}`)}
            </Tag>
            {isDevIdentity ? (
              <>
                <Tag color="blue">{t("header.localDevIdentity")}</Tag>
                <Flex align="center" gap={4}>
                  <label htmlFor="tenant-switch" style={headerTextStyle}>
                    {t("header.tenant")}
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
                    {t("header.region")}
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
                    {t("header.identity")}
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
                  <span style={headerTextStyle}>
                    {t("header.tenant")}：{tenant.name}
                  </span>
                  <Tag>{tenant.id}</Tag>
                </Space>
                <Flex align="center" gap={4}>
                  <label htmlFor="region-switch" style={headerTextStyle}>
                    {t("header.region")}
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
                  <Tag color="blue">
                    {t("header.role")}：{role.name}
                  </Tag>
                  {session ? (
                    <Tag color={session.mfaVerified ? "green" : "red"}>
                      MFA {session.mfaVerified ? tr("已验证") : tr("未验证")}
                    </Tag>
                  ) : null}
                </Space>
                {oidcSession && session ? (
                  <>
                    <Button size="small" loading={refreshPending} onClick={() => void handleRefresh()}>
                      {t("header.refresh")}
                    </Button>
                    <Button
                      size="small"
                      danger
                      loading={logoutPending}
                      onClick={() => void handleLogout()}
                    >
                      {t("header.logout")}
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
          <nav aria-label={tr("主导航")} style={{ paddingTop: 8 }}>
            {NAV_PATHS.map((path) => (
              <NavLink
                key={path}
                to={path}
                style={({ isActive }) => ({
                  display: "block",
                  padding: "10px 24px",
                  color: token.colorTextLightSolid,
                  background: isActive ? token.colorPrimary : "transparent",
                  textDecoration: "none",
                })}
              >
                {t(`nav.${routeKey(path)}`)}
              </NavLink>
            ))}
          </nav>
        </Sider>
        <Content id="main-content" tabIndex={-1} style={{ padding: 24 }}>
          <Space direction="vertical" size={16} style={{ width: "100%" }}>
            <Breadcrumb
              items={[
                { title: <Link to="/devices">{t("breadcrumb.home")}</Link> },
                { title: tenant.name },
                { title: region.name },
                { title: pageTitle },
              ]}
            />
            {noticeBanner ? <Alert type="info" showIcon message={noticeBanner} /> : null}
            <Alert
              type="info"
              showIcon
              message={
                <Space wrap size={8}>
                  <span>
                    {t("header.dataScope")}
                    {tenant.name} / {region.name}
                  </span>
                  <Tag>tenant_id={tenant.id}</Tag>
                  <Tag>region_id={region.id}</Tag>
                  {isDevIdentity ? <Tag color="blue">{tr("DEV 测试身份头")}</Tag> : null}
                </Space>
              }
              description={
                isDevIdentity
                  ? t("header.devHint", { role: role.name })
                  : session
                    ? t("header.oidcHint", {
                        user: session.userId,
                        roles: session.roles.join("、"),
                        absolute: formatDateTime(session.absoluteExpiresAt),
                        idle: formatDateTime(session.idleExpiresAt),
                      })
                    : t("header.sessionHint")
              }
            />
            <Outlet key={`${locale}|${timezone}`} />
          </Space>
        </Content>
      </Layout>
    </Layout>
  );
}
