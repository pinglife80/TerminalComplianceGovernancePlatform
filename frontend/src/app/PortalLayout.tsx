import { tr } from "../shared/portal/text";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Alert,
  Badge,
  Breadcrumb,
  Button,
  Drawer,
  Layout,
  Tag,
  Typography,
  message,
  theme,
} from "antd";
import { useEffect, useMemo, useRef, useState, type CSSProperties, type FormEvent } from "react";
import { Link, NavLink, Outlet, useLocation, useNavigate } from "react-router-dom";
import { listAlerts } from "../shared/api/bffClient";
import { PortalUnauthorizedError } from "../shared/api/errors";
import { formatDateTime } from "../shared/format";
import { configureRumContext } from "../shared/observability/rum";
import { useAppearance } from "../shared/portal/AppearanceContext";
import { PORTAL_LOCALES, TIMEZONE_OPTIONS, type PortalLocale } from "../shared/portal/i18n";
import { usePortal } from "../shared/portal/PortalContext";
import type { RoleId } from "../shared/portal/catalog";
import { useRealtimeEvents } from "../shared/realtime/useRealtimeEvents";

const { Header, Sider, Content } = Layout;

const HELP_URL =
  import.meta.env.VITE_HELP_URL ??
  "https://github.com/pinglife80/TerminalComplianceGovernancePlatform/blob/main/docs/runbook.md";

const USER_MANUAL_URL =
  import.meta.env.VITE_USER_MANUAL_URL ??
  "https://github.com/pinglife80/TerminalComplianceGovernancePlatform/blob/main/docs/user-manual.md";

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
    can,
    setTenant,
    setRegion,
    setRole,
    refreshSession,
    refreshPending,
    logout,
    logoutPending,
  } = usePortal();
  const { t, locale, setLocale, timezone, setTimezone, config } = useAppearance();
  const queryClient = useQueryClient();
  const { token } = theme.useToken();
  const location = useLocation();
  const navigate = useNavigate();
  const pageKey = routeKey(location.pathname);
  const pageTitle = NAV_PATHS.includes(location.pathname as (typeof NAV_PATHS)[number])
    ? t(`page.${pageKey}`)
    : t("app.title");
  const headerTextStyle: CSSProperties = { color: token.colorTextLightSolid };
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
  const [navOpen, setNavOpen] = useState(false);
  const [searchValue, setSearchValue] = useState("");
  const searchRef = useRef<HTMLInputElement>(null);
  const helpMenuRef = useRef<HTMLDetailsElement>(null);
  const userMenuRef = useRef<HTMLDetailsElement>(null);

  useEffect(() => {
    configureRumContext({ tenantId: tenant.id, regionId: region.id });
  }, [tenant.id, region.id]);

  useEffect(() => {
    if (helpMenuRef.current) {
      helpMenuRef.current.open = false;
    }
    if (userMenuRef.current) {
      userMenuRef.current.open = false;
    }
  }, [location.pathname, navOpen]);

  useEffect(() => {
    const handlePointerDown = (event: PointerEvent) => {
      const target = event.target as Node | null;
      if (!target) {
        return;
      }
      for (const menuRef of [helpMenuRef, userMenuRef]) {
        const element = menuRef.current;
        if (element && !element.contains(target)) {
          element.open = false;
        }
      }
    };
    const handleMenuKeyDown = (event: KeyboardEvent) => {
      if (event.key !== "Escape") {
        return;
      }
      for (const menuRef of [helpMenuRef, userMenuRef]) {
        const element = menuRef.current;
        if (element?.open) {
          element.open = false;
          element.querySelector("summary")?.focus();
        }
      }
    };
    document.addEventListener("pointerdown", handlePointerDown);
    window.addEventListener("keydown", handleMenuKeyDown);
    return () => {
      document.removeEventListener("pointerdown", handlePointerDown);
      window.removeEventListener("keydown", handleMenuKeyDown);
    };
  }, []);

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key !== "/" || event.ctrlKey || event.metaKey || event.altKey) {
        return;
      }
      const target = event.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.tagName === "SELECT" ||
          target.isContentEditable)
      ) {
        return;
      }
      event.preventDefault();
      searchRef.current?.focus();
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, []);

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
      // SSE 断线三次后降级为轮询：周期性刷新核心查询（含节点状态），恢复后 SSE 自动接管。
      void queryClient.invalidateQueries({ queryKey: ["alerts"] });
      void queryClient.invalidateQueries({ queryKey: ["actions"] });
      void queryClient.invalidateQueries({ queryKey: ["nodes"] });
    },
  });

  const canReadAlerts = can("alert:read");
  const alertBadgeQuery = useQuery({
    queryKey: ["alerts", "nav", tenant.id, region.id, role.id],
    queryFn: () =>
      listAlerts({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        page: 1,
        pageSize: 50,
      }),
    enabled: realtimeEnabled && canReadAlerts,
    retry: false,
    staleTime: 30_000,
  });
  const openAlertCount = useMemo(
    () =>
      (alertBadgeQuery.data?.items ?? []).filter(
        (item) => item.state !== "CLOSED" && item.state !== "RESOLVED",
      ).length,
    [alertBadgeQuery.data],
  );

  const searchPages = useMemo(
    () =>
      NAV_PATHS.map((path) => ({
        path,
        label: t(`nav.${routeKey(path)}`),
      })),
    [t],
  );

  const handleSearchSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const query = searchValue.trim();
    if (!query) {
      searchRef.current?.focus();
      return;
    }
    const matched = searchPages.find(
      (item) =>
        item.label.toLowerCase() === query.toLowerCase() || item.path === query,
    );
    setSearchValue("");
    setNavOpen(false);
    navigate(matched ? matched.path : `/devices?keyword=${encodeURIComponent(query)}`);
  };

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

  const realtimeColor =
    realtime.status === "connected"
      ? "success"
      : realtime.status === "polling"
        ? "orange"
        : "blue";
  const lastEventLabel = realtime.lastEventAt
    ? t("realtime.lastEvent", { p0: formatDateTime(realtime.lastEventAt) })
    : t("realtime.lastEventNone");
  const realtimeTitle = t("realtime.statusTitle", {
    p0: realtime.status,
    p1: String(realtime.eventCount),
    p2: realtime.lastEventAt ? formatDateTime(realtime.lastEventAt) : t("realtime.lastEventNone"),
  });
  const scopeTooltip = t("header.scopeTooltip", { p0: tenant.id, p1: region.id });
  const roleLabel = t(`role.${role.id}`);
  const closeHelpMenu = () => {
    if (helpMenuRef.current) {
      helpMenuRef.current.open = false;
    }
  };
  const sessionHint = isDevIdentity
    ? t("header.devHint", { role: roleLabel })
    : session
      ? t("header.oidcHint", {
          user: session.userId,
          roles: session.roles.join("、"),
          absolute: formatDateTime(session.absoluteExpiresAt),
          idle: formatDateTime(session.idleExpiresAt),
        })
      : t("header.sessionHint");

  const navLinks = (
    <nav aria-label={t("header.navTitle")} className="portal-nav">
      {NAV_PATHS.map((path) => (
        <NavLink
          key={path}
          to={path}
          onClick={() => setNavOpen(false)}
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
  );

  return (
    <Layout style={{ minHeight: "100vh" }}>
      <Header className="portal-header" style={{ color: token.colorTextLightSolid }}>
        <a className="skip-link" href="#main-content">
          {t("header.skipToMain")}
        </a>
        <div className="portal-header-inner">
          <Button
            className="mobile-nav-button"
            type="text"
            onClick={() => setNavOpen(true)}
            aria-label={t("header.openNav")}
            style={headerTextStyle}
          >
            {t("header.openNav")}
          </Button>
          <Typography.Title
            level={1}
            className="portal-brand"
            title={t("app.title")}
            style={{ ...headerTextStyle, fontSize: token.fontSizeLG, margin: 0 }}
          >
            {t("app.title")}
          </Typography.Title>
          <form
            role="search"
            aria-label={t("header.globalSearch")}
            className="portal-search"
            onSubmit={handleSearchSubmit}
          >
            <input
              ref={searchRef}
              id="global-search"
              name="globalSearch"
              type="search"
              list="global-search-pages"
              className="header-search-input"
              aria-label={t("header.globalSearch")}
              placeholder={t("header.searchPlaceholder")}
              title={t("header.searchHint")}
              autoComplete="off"
              spellCheck={false}
              value={searchValue}
              onChange={(event) => setSearchValue(event.target.value)}
            />
            <datalist id="global-search-pages">
              {searchPages.map((item) => (
                <option key={item.path} value={item.label} label={item.path} />
              ))}
            </datalist>
          </form>
          <div className="portal-scope">
            <span
              className="header-scope-text"
              style={headerTextStyle}
              title={scopeTooltip}
            >
              {tenant.name} / {region.name}
            </span>
            <span className="sr-only" translate="no">
              tenant_id={tenant.id} region_id={region.id}
            </span>
            {isDevIdentity ? (
              <>
                <Tag color="blue" className="dev-identity-tag">
                  {t("header.localDevIdentity")}
                </Tag>
                <div className="header-field">
                  <label htmlFor="tenant-switch" style={headerTextStyle}>
                    {t("header.tenant")}
                  </label>
                  <select
                    id="tenant-switch"
                    name="tenant"
                    aria-label={t("header.tenant")}
                    value={tenant.id}
                    onChange={(event) => setTenant(event.target.value)}
                    style={{ ...selectStyle, maxWidth: 130 }}
                  >
                    {tenants.map((item) => (
                      <option key={item.id} value={item.id}>
                        {item.name}
                      </option>
                    ))}
                  </select>
                </div>
                <div className="header-field">
                  <label htmlFor="region-switch" style={headerTextStyle}>
                    {t("header.region")}
                  </label>
                  <select
                    id="region-switch"
                    name="region"
                    aria-label={t("header.region")}
                    value={region.id}
                    onChange={(event) => handleRegionChange(event.target.value)}
                    style={{ ...selectStyle, maxWidth: 140 }}
                  >
                    {regions.map((item) => (
                      <option key={item.id} value={item.id}>
                        {item.name}
                      </option>
                    ))}
                  </select>
                </div>
                <div className="header-field">
                  <label htmlFor="role-switch" style={headerTextStyle}>
                    {t("header.identity")}
                  </label>
                  <select
                    id="role-switch"
                    name="role"
                    aria-label={t("header.identity")}
                    value={role.id}
                    onChange={(event) => setRole(event.target.value as RoleId)}
                    style={{ ...selectStyle, maxWidth: 120 }}
                  >
                    {roles.map((item) => (
                      <option key={item.id} value={item.id}>
                        {t(`role.${item.id}`)}
                      </option>
                    ))}
                  </select>
                </div>
              </>
            ) : (
              <>
                <div className="header-field">
                  <label htmlFor="region-switch" style={headerTextStyle}>
                    {t("header.region")}
                  </label>
                  <select
                    id="region-switch"
                    name="region"
                    aria-label={t("header.region")}
                    value={region.id}
                    onChange={(event) => handleRegionChange(event.target.value)}
                    style={{ ...selectStyle, maxWidth: 150 }}
                  >
                    {regions.map((item) => (
                      <option key={item.id} value={item.id}>
                        {item.name}
                      </option>
                    ))}
                  </select>
                </div>
                <Tag color="blue">{t("header.roleTag", { role: roleLabel })}</Tag>
                {session ? (
                  <Tag color={session.mfaVerified ? "success" : "red"}>
                    MFA {session.mfaVerified ? tr("已验证") : tr("未验证")}
                  </Tag>
                ) : null}
              </>
            )}
          </div>
          <div className="portal-actions">
            <Link
              to="/alerts"
              className="alerts-entry"
              style={headerTextStyle}
              title={t("header.alertsAria", { p0: String(openAlertCount) })}
            >
              <Badge count={openAlertCount} size="small" overflowCount={99}>
                <span className="alerts-entry-label" style={headerTextStyle}>{t("header.alertsEntry")}</span>
              </Badge>
            </Link>
            <details className="menu-details help-menu" ref={helpMenuRef}>
              <summary className="menu-trigger" style={headerTextStyle} aria-label={t("header.help")}>
                {t("header.help")}
              </summary>
              <div className="menu-panel help-panel">
                <a
                  className="menu-link"
                  href={HELP_URL}
                  target="_blank"
                  rel="noopener noreferrer"
                  onClick={closeHelpMenu}
                >
                  {t("header.helpRunbook")}
                </a>
                <a
                  className="menu-link"
                  href={USER_MANUAL_URL}
                  target="_blank"
                  rel="noopener noreferrer"
                  onClick={closeHelpMenu}
                >
                  {t("header.helpUserManual")}
                </a>
                <Link className="menu-link" to="/audit" onClick={closeHelpMenu}>
                  {t("header.helpAudit")}
                </Link>
                <span className="menu-hint menu-hint-desktop">{t("header.helpShortcuts")}</span>
                <span className="menu-hint menu-hint-mobile">{t("header.helpShortcutsTouch")}</span>
              </div>
            </details>
            <div className="realtime-box">
              <Tag color={realtimeColor} title={realtimeTitle}>
                {t(`realtime.${realtime.status}`)}
              </Tag>
              <span className="realtime-meta" aria-live="polite">
                {t("realtime.eventsSummary", { p0: String(realtime.eventCount) })} · {lastEventLabel}
              </span>
            </div>
            <details className="menu-details user-menu" ref={userMenuRef}>
              <summary
                className="menu-trigger"
                style={headerTextStyle}
                aria-label={`${t("header.userMenu")} ${session?.userId ?? roleLabel}`}
                title={session?.userId ?? roleLabel}
              >
                {t("header.userMenu")}
              </summary>
              <div className="menu-panel user-panel">
                <div className="menu-section">
                  <label htmlFor="locale-switch">{t("header.locale")}</label>
                  <select
                    id="locale-switch"
                    name="locale"
                    aria-label={t("header.locale")}
                    value={locale}
                    onChange={(event) => setLocale(event.target.value as PortalLocale)}
                    style={selectStyle}
                  >
                    {PORTAL_LOCALES.map((item) => (
                      <option key={item} value={item}>
                        {item === "zh-CN" ? tr("中文") : "English"}
                      </option>
                    ))}
                  </select>
                </div>
                <div className="menu-section">
                  <label htmlFor="timezone-switch">{t("header.timezone")}</label>
                  <select
                    id="timezone-switch"
                    name="timezone"
                    aria-label={t("header.timezone")}
                    value={timezone}
                    onChange={(event) => setTimezone(event.target.value)}
                    style={selectStyle}
                  >
                    {timezoneOptions.map((option) => (
                      <option key={option.value} value={option.value}>
                        {option.label}
                      </option>
                    ))}
                  </select>
                </div>
                {oidcSession && session ? (
                  <>
                    <div className="menu-session-info">
                      <strong>{t("header.sessionLabel")}</strong>
                      <span>
                        {t("header.sessionUser")}：{session.userId}
                      </span>
                      <span>
                        {t("header.sessionRoles")}：{session.roles.join("、")}
                      </span>
                      <span>
                        {t("header.sessionExpires")}：{formatDateTime(session.absoluteExpiresAt)}
                      </span>
                    </div>
                    <div className="menu-actions">
                      <Button
                        size="small"
                        loading={refreshPending}
                        onClick={() => void handleRefresh()}
                      >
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
                    </div>
                  </>
                ) : null}
              </div>
            </details>
          </div>
        </div>
      </Header>
      <Layout>
        <Sider width={208} theme="dark" className="portal-sider">
          {navLinks}
        </Sider>
        <Drawer
          title={<span style={headerTextStyle}>{t("header.navTitle")}</span>}
          placement="left"
          open={navOpen}
          onClose={() => setNavOpen(false)}
          size={280}
          className="portal-nav-drawer"
          styles={{
            body: { background: config.themeSiderBg, padding: 0 },
            header: { background: config.themeSiderBg, borderBottom: 0 },
          }}
          destroyOnHidden
        >
          {navLinks}
        </Drawer>
        <Content id="main-content" tabIndex={-1} className="portal-content">
          <div className="portal-content-stack">
            <Breadcrumb
              items={[
                { title: <Link to="/devices">{t("breadcrumb.home")}</Link> },
                { title: tenant.name },
                { title: region.name },
                { title: pageTitle },
              ]}
            />
            <Alert
              type="info"
              showIcon
              className="scope-banner"
              title={
                <span className="scope-banner-line">
                  <span className="scope-banner-text" title={scopeTooltip}>
                    {t("header.dataScope", { p0: `${tenant.name} / ${region.name}` })}
                  </span>
                  {noticeBanner ? (
                    <span className="scope-banner-notice">{noticeBanner}</span>
                  ) : null}
                </span>
              }
              description={
                <details className="scope-banner-details">
                  <summary>{t("header.sessionDetails")}</summary>
                  <span className="scope-banner-hint">{sessionHint}</span>
                </details>
              }
            />
            <Outlet key={`${locale}|${timezone}|${tenant.id}|${region.id}|${role.id}`} />
          </div>
        </Content>
      </Layout>
    </Layout>
  );
}
