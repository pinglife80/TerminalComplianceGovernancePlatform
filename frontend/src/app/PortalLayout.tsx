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
import { PortalIcon, type PortalIconName } from "../shared/components/PortalIcon";
import { formatDateTime } from "../shared/format";
import { configureRumContext } from "../shared/observability/rum";
import { useAppearance } from "../shared/portal/AppearanceContext";
import { PORTAL_LOCALES, TIMEZONE_OPTIONS, type PortalLocale } from "../shared/portal/i18n";
import { usePortal } from "../shared/portal/PortalContext";
import type { RoleId } from "../shared/portal/catalog";
import { useRealtimeEvents } from "../shared/realtime/useRealtimeEvents";
import { tr } from "../shared/portal/text";

const { Header, Sider, Content } = Layout;

const HELP_URL =
  import.meta.env.VITE_HELP_URL ??
  "https://github.com/pinglife80/TerminalComplianceGovernancePlatform/blob/main/docs/runbook.md";

const USER_MANUAL_URL =
  import.meta.env.VITE_USER_MANUAL_URL ??
  "https://github.com/pinglife80/TerminalComplianceGovernancePlatform/blob/main/docs/user-manual.md";

const NAV_GROUPS = [
  {
    id: "situation",
    labelKey: "nav.group.situation",
    paths: ["/overview", "/devices", "/compliance-results", "/actions", "/alerts"],
  },
  {
    id: "governance",
    labelKey: "nav.group.governance",
    paths: ["/rules", "/policies", "/configs", "/lists"],
  },
  {
    id: "collab",
    labelKey: "nav.group.collab",
    paths: ["/federation", "/autonomy"],
  },
  {
    id: "insight",
    labelKey: "nav.group.insight",
    paths: ["/audit", "/reports"],
  },
  {
    id: "platform",
    labelKey: "nav.group.platform",
    paths: ["/models", "/access", "/datasources", "/settings", "/runtime"],
  },
] as const;

const NAV_PATHS: readonly string[] = NAV_GROUPS.flatMap((group) => [...group.paths]);

const SIDER_STORAGE_KEY = "tcgp.portal.siderCollapsed";

function routeKey(path: string): string {
  return path.replace(/^\//, "");
}

function readSiderPreference(): boolean {
  if (typeof window === "undefined") {
    return false;
  }
  try {
    const stored = window.localStorage.getItem(SIDER_STORAGE_KEY);
    if (stored === "1") {
      return true;
    }
    if (stored === "0") {
      return false;
    }
  } catch {
    // 忽略禁用存储环境；仅影响侧栏展开偏好。
  }
  return (
    typeof window.matchMedia === "function" &&
    window.matchMedia("(max-width: 1280px)").matches
  );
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
  const pageTitle = NAV_PATHS.includes(location.pathname)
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
  const [siderCollapsed, setSiderCollapsed] = useState<boolean>(readSiderPreference);
  const [searchValue, setSearchValue] = useState("");
  const searchRef = useRef<HTMLInputElement>(null);
  const helpMenuRef = useRef<HTMLDetailsElement>(null);
  const userMenuRef = useRef<HTMLDetailsElement>(null);
  const shellStyle = {
    "--sider-width": siderCollapsed ? "64px" : "240px",
    "--portal-primary": token.colorPrimary,
  } as CSSProperties;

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

  const toggleSider = () => {
    setSiderCollapsed((current) => {
      const next = !current;
      try {
        window.localStorage.setItem(SIDER_STORAGE_KEY, next ? "1" : "0");
      } catch {
        // 忽略禁用存储环境；仅影响侧栏展开偏好。
      }
      return next;
    });
  };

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
  const siderToggleLabel = siderCollapsed ? t("nav.expand") : t("nav.collapse");

  const navLinks = (
    <nav aria-label={t("header.navTitle")} className="portal-nav">
      {NAV_GROUPS.map((group) => (
        <div className="nav-group" key={group.id}>
          <div className="nav-group-title">{t(group.labelKey)}</div>
          <ul className="nav-group-list">
            {group.paths.map((path) => {
              const key = routeKey(path);
              const label = t(`nav.${key}`);
              return (
                <li key={path}>
                  <NavLink
                    to={path}
                    onClick={() => setNavOpen(false)}
                    className={({ isActive }) => `nav-item${isActive ? " is-active" : ""}`}
                    title={siderCollapsed ? label : undefined}
                  >
                    <PortalIcon
                      name={key as PortalIconName}
                      size={18}
                      className="nav-item-icon"
                    />
                    <span className="nav-item-label">{label}</span>
                  </NavLink>
                </li>
              );
            })}
          </ul>
        </div>
      ))}
    </nav>
  );

  return (
    <Layout
      className={`portal-shell${siderCollapsed ? " is-sider-collapsed" : ""}`}
      style={shellStyle}
    >
      <Header className="portal-header" style={{ color: token.colorTextLightSolid }}>
        <a className="skip-link" href="#main-content">
          {t("header.skipToMain")}
        </a>
        <div className="portal-header-inner">
          <div className="portal-brand-zone">
            <button
              type="button"
              className="mobile-nav-button"
              onClick={() => setNavOpen(true)}
              aria-label={t("header.openNav")}
              title={t("header.openNav")}
            >
              <PortalIcon name="menu" size={20} />
            </button>
            <span className="brand-mark" aria-hidden="true">
              <PortalIcon name="shield" size={20} />
            </span>
            <Typography.Title
              level={1}
              className="portal-brand"
              title={t("app.title")}
              style={{ ...headerTextStyle, fontSize: token.fontSizeLG, margin: 0 }}
            >
              {t("app.title")}
            </Typography.Title>
          </div>
          <div className="portal-topbar">
            <div className="portal-topbar-left">
              <div className="scope-switcher" title={scopeTooltip}>
                <span className="sr-only">
                  {t("header.dataScope", { p0: `${tenant.name} / ${region.name}` })}
                </span>
                <span className="sr-only" translate="no">
                  tenant_id={tenant.id} region_id={region.id}
                </span>
                {isDevIdentity ? (
                  <>
                    <span className="dev-identity-tag">{t("header.localDevIdentity")}</span>
                    <div className="header-field dev-field dev-field-tenant">
                      <label className="sr-only" htmlFor="tenant-switch">
                        {t("header.tenant")}
                      </label>
                      <select
                        id="tenant-switch"
                        className="scope-select"
                        name="tenant"
                        aria-label={t("header.tenant")}
                        value={tenant.id}
                        onChange={(event) => setTenant(event.target.value)}
                      >
                        {tenants.map((item) => (
                          <option key={item.id} value={item.id}>
                            {item.name}
                          </option>
                        ))}
                      </select>
                    </div>
                    <div className="header-field region-field">
                      <label className="sr-only" htmlFor="region-switch">
                        {t("header.region")}
                      </label>
                      <select
                        id="region-switch"
                        className="scope-select"
                        name="region"
                        aria-label={t("header.region")}
                        value={region.id}
                        onChange={(event) => handleRegionChange(event.target.value)}
                      >
                        {regions.map((item) => (
                          <option key={item.id} value={item.id}>
                            {item.name}
                          </option>
                        ))}
                      </select>
                    </div>
                    <div className="header-field dev-field dev-field-role">
                      <label className="sr-only" htmlFor="role-switch">
                        {t("header.identity")}
                      </label>
                      <select
                        id="role-switch"
                        className="scope-select"
                        name="role"
                        aria-label={t("header.identity")}
                        value={role.id}
                        onChange={(event) => setRole(event.target.value as RoleId)}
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
                    <span className="scope-tenant" title={tenant.name}>
                      {tenant.name}
                    </span>
                    <span className="scope-sep" aria-hidden="true">
                      /
                    </span>
                    <div className="header-field region-field">
                      <label className="sr-only" htmlFor="region-switch">
                        {t("header.region")}
                      </label>
                      <select
                        id="region-switch"
                        className="scope-select"
                        name="region"
                        aria-label={t("header.region")}
                        value={region.id}
                        onChange={(event) => handleRegionChange(event.target.value)}
                      >
                        {regions.map((item) => (
                          <option key={item.id} value={item.id}>
                            {item.name}
                          </option>
                        ))}
                      </select>
                    </div>
                  </>
                )}
              </div>
            </div>
            <form
              role="search"
              aria-label={t("header.globalSearch")}
              className="portal-search"
              onSubmit={handleSearchSubmit}
            >
              <span className="search-icon" aria-hidden="true">
                <PortalIcon name="search" size={16} />
              </span>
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
              <kbd className="search-kbd" aria-hidden="true">
                /
              </kbd>
              <datalist id="global-search-pages">
                {searchPages.map((item) => (
                  <option key={item.path} value={item.label} label={item.path} />
                ))}
              </datalist>
            </form>
            <div className="portal-actions">
              <div
                className={`realtime-box realtime-box--${realtime.status}`}
                title={realtimeTitle}
                role="status"
                aria-label={realtimeTitle}
                aria-live="polite"
              >
                <span className="realtime-dot" aria-hidden="true" />
                <span className="realtime-label">{t(`realtime.${realtime.status}`)}</span>
              </div>
              <Link
                to="/alerts"
                className="alerts-entry"
                style={headerTextStyle}
                aria-label={t("header.alertsAria", { p0: String(openAlertCount) })}
                title={t("header.alertsAria", { p0: String(openAlertCount) })}
              >
                <Badge count={openAlertCount} size="small" overflowCount={99}>
                  <span className="alerts-entry-icon" aria-hidden="true">
                    <PortalIcon name="alerts" size={19} />
                  </span>
                </Badge>
              </Link>
              <details className="menu-details help-menu" ref={helpMenuRef}>
                <summary
                  className="menu-trigger icon-trigger"
                  style={headerTextStyle}
                  aria-label={t("header.help")}
                  title={t("header.help")}
                >
                  <PortalIcon name="help" size={19} />
                  <PortalIcon name="chevron-down" size={12} className="menu-caret" />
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
              <details className="menu-details user-menu" ref={userMenuRef}>
                <summary
                  className="menu-trigger user-trigger"
                  style={headerTextStyle}
                  aria-label={`${t("header.userMenu")} ${roleLabel} ${session?.userId ?? ""}`.trim()}
                  title={session?.userId ?? roleLabel}
                >
                  <span className="user-avatar" aria-hidden="true">
                    <PortalIcon name="user" size={16} />
                  </span>
                  <span className="user-trigger-label">{roleLabel}</span>
                  <PortalIcon name="chevron-down" size={12} className="menu-caret" />
                </summary>
                <div className="menu-panel user-panel">
                  <div className="menu-identity">
                    <span className="user-avatar user-avatar--large" aria-hidden="true">
                      <PortalIcon name="user" size={20} />
                    </span>
                    <div className="menu-identity-text">
                      <strong>{session?.userId ?? tenant.name}</strong>
                      <span className="menu-role">{t("header.roleTag", { role: roleLabel })}</span>
                      {oidcSession && session ? (
                        <div className="menu-identity-tags">
                          <Tag color={session.mfaVerified ? "success" : "red"}>
                            MFA {session.mfaVerified ? tr("已验证") : tr("未验证")}
                          </Tag>
                        </div>
                      ) : null}
                    </div>
                  </div>
                  <div className="menu-section">
                    <label htmlFor="locale-switch">{t("header.locale")}</label>
                    <select
                      id="locale-switch"
                      name="locale"
                      aria-label={t("header.locale")}
                      value={locale}
                      onChange={(event) => setLocale(event.target.value as PortalLocale)}
                      style={{ ...selectStyle, width: "100%" }}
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
                      style={{ ...selectStyle, width: "100%" }}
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
                          loading={refreshPending}
                          onClick={() => void handleRefresh()}
                        >
                          {t("header.refresh")}
                        </Button>
                        <Button
                          danger
                          loading={logoutPending}
                          onClick={() => void handleLogout()}
                        >
                          {t("header.logout")}
                        </Button>
                      </div>
                    </>
                  ) : null}
                  <p className="menu-session-hint">{sessionHint}</p>
                </div>
              </details>
            </div>
          </div>
        </div>
      </Header>
      <Layout className="portal-body">
        <Sider
          width={siderCollapsed ? 64 : 240}
          theme="dark"
          className={`portal-sider${siderCollapsed ? " is-collapsed" : ""}`}
        >
          <div className="sider-inner">
            <div className="sider-head">
              <button
                type="button"
                className="sider-toggle"
                onClick={toggleSider}
                aria-label={siderToggleLabel}
                aria-expanded={!siderCollapsed}
                title={siderToggleLabel}
              >
                <PortalIcon name="panel-left" size={18} />
                <span className="sider-toggle-label">{t("nav.collapse")}</span>
              </button>
            </div>
            <div className="sider-scroll">{navLinks}</div>
          </div>
        </Sider>
        <Drawer
          title={<span style={headerTextStyle}>{t("header.navTitle")}</span>}
          placement="left"
          open={navOpen}
          onClose={() => setNavOpen(false)}
          size={300}
          className="portal-nav-drawer"
          styles={{
            body: { background: config.themeSiderBg, padding: 0, overflowY: "auto" },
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
            {noticeBanner ? (
              <Alert
                type="info"
                showIcon
                className="notice-banner"
                title={noticeBanner}
              />
            ) : null}
            <Outlet key={`${locale}|${timezone}|${tenant.id}|${region.id}|${role.id}`} />
          </div>
        </Content>
      </Layout>
    </Layout>
  );
}
