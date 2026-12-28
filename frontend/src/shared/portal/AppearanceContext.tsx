import { useQuery } from "@tanstack/react-query";
import { App as AntdApp, ConfigProvider } from "antd";
import enUS from "antd/locale/en_US";
import zhCN from "antd/locale/zh_CN";
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { buildPortalTheme } from "../../app/theme";
import { getPortalConfig, type PortalConfig } from "../api/bffClient";
import { configureFormatting } from "../format";
import {
  PORTAL_LOCALES,
  TIMEZONE_OPTIONS,
  interpolate,
  normalizeLocale,
  translate,
  type PortalLocale,
} from "./i18n";
import { usePortal } from "./PortalContext";
import { setActiveLocale } from "./text";

interface AppearanceContextValue {
  config: PortalConfig;
  locale: PortalLocale;
  timezone: string;
  setLocale: (locale: PortalLocale) => void;
  setTimezone: (timezone: string) => void;
  t: (key: string, values?: Record<string, string>) => string;
  configLoading: boolean;
}

const AppearanceContext = createContext<AppearanceContextValue | null>(null);

const STORAGE_LOCALE = "tcgp.portal.locale";
const STORAGE_TIMEZONE = "tcgp.portal.timezone";

function readPreference(key: string): string | null {
  if (typeof window === "undefined") {
    return null;
  }
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function writePreference(key: string, value: string): void {
  if (typeof window === "undefined") {
    return;
  }
  try {
    window.localStorage.setItem(key, value);
  } catch {
    // 忽略禁用存储环境；偏好仅改善体验，不承载敏感数据。
  }
}

function fallbackConfig(tenantId: string, regionId: string): PortalConfig {
  return {
    tenantId,
    regionId,
    brandName: "终端合规治理平台",
    logoText: "TCGP",
    themePrimaryColor: "#1f5eff",
    themeHeaderBg: "#0b1b3a",
    themeSiderBg: "#0b1b3a",
    defaultLocale: "zh-CN",
    timezone: "Asia/Shanghai",
    copy: {},
    version: 0,
    updatedBy: null,
    updatedAt: null,
    notificationTemplates: {},
    glossary: {},
  };
}

/**
 * 门户外观与国际化上下文：读取当前租户/区域的品牌、主题、默认语言/时区与文案覆盖，
 * 驱动 Ant Design 主题、i18n 文案与全局时间格式化（UTC 存储、本地时区展示）。
 */
export function PortalAppearanceProvider({ children }: { children: ReactNode }) {
  const { authStatus, tenant, region, role, can } = usePortal();
  const enabled =
    (authStatus === "dev-headers" || authStatus === "authenticated") && can("config:read");
  const context = { tenantId: tenant.id, regionId: region.id, role: role.id };
  const query = useQuery({
    queryKey: ["portal-config", tenant.id, region.id, role.id],
    queryFn: () => getPortalConfig(context),
    enabled,
    retry: false,
    staleTime: 60_000,
  });

  const rawConfig = useMemo(
    () => query.data ?? fallbackConfig(tenant.id, region.id),
    [query.data, tenant.id, region.id],
  );
  const [localeOverride, setLocaleOverride] = useState<PortalLocale | null>(() =>
    normalizeLocale(readPreference(STORAGE_LOCALE)),
  );
  const [timezoneOverride, setTimezoneOverride] = useState<string | null>(
    () => readPreference(STORAGE_TIMEZONE),
  );

  useEffect(() => {
    if (localeOverride) {
      writePreference(STORAGE_LOCALE, localeOverride);
    }
  }, [localeOverride]);

  useEffect(() => {
    if (timezoneOverride) {
      writePreference(STORAGE_TIMEZONE, timezoneOverride);
    }
  }, [timezoneOverride]);

  const locale: PortalLocale =
    localeOverride ?? normalizeLocale(rawConfig.defaultLocale) ?? "zh-CN";
  const timezone = timezoneOverride ?? rawConfig.timezone ?? "Asia/Shanghai";
  const config = useMemo<PortalConfig>(
    () =>
      query.data
        ? rawConfig
        : { ...rawConfig, brandName: translate(locale, "app.title") },
    [query.data, rawConfig, locale],
  );
  configureFormatting({ locale, timeZone: timezone });
  setActiveLocale(locale);

  const t = useCallback(
    (key: string, values?: Record<string, string>) => {
      const message = translate(locale, key, {
        copy: config.copy,
        brandName: config.brandName,
      });
      return values ? interpolate(message, values) : message;
    },
    [config.brandName, config.copy, locale],
  );

  useEffect(() => {
    if (typeof document === "undefined") {
      return;
    }
    const root = document.documentElement;
    root.lang = locale;
    root.dir = "ltr";
    document.title = t("app.title");
  }, [locale, t]);

  const setLocale = useCallback((next: PortalLocale) => {
    setLocaleOverride(PORTAL_LOCALES.includes(next) ? next : "zh-CN");
  }, []);
  const setTimezone = useCallback((next: string) => {
    if (TIMEZONE_OPTIONS.some((option) => option.value === next)) {
      setTimezoneOverride(next);
    }
  }, []);

  const theme = useMemo(
    () =>
      buildPortalTheme({
        primaryColor: config.themePrimaryColor,
        headerBg: config.themeHeaderBg,
        siderBg: config.themeSiderBg,
      }),
    [config.themePrimaryColor, config.themeHeaderBg, config.themeSiderBg],
  );

  const value = useMemo<AppearanceContextValue>(
    () => ({
      config,
      locale,
      timezone,
      setLocale,
      setTimezone,
      t,
      configLoading: query.isPending && enabled,
    }),
    [config, locale, timezone, setLocale, setTimezone, t, query.isPending, enabled],
  );

  return (
    <AppearanceContext.Provider value={value}>
      <ConfigProvider
        locale={locale === "en-US" ? enUS : zhCN}
        theme={theme}
        button={{ autoInsertSpace: false }}
      >
        <AntdApp component={false}>{children}</AntdApp>
      </ConfigProvider>
    </AppearanceContext.Provider>
  );
}

export function useAppearance(): AppearanceContextValue {
  const value = useContext(AppearanceContext);
  if (!value) {
    throw new Error("useAppearance 必须在 PortalAppearanceProvider 内使用");
  }
  return value;
}
