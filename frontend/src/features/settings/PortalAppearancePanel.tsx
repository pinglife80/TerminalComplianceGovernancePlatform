import { tr } from "../../shared/portal/text";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Card, Input, Space, Typography, message } from "antd";
import { useState } from "react";
import {
  resetPortalConfig,
  updatePortalConfig,
  type PortalConfigUpdateInput,
} from "../../shared/api/bffClient";
import { PortalForbiddenError, PortalValidationError, errorMessage } from "../../shared/api/errors";
import { useAppearance } from "../../shared/portal/AppearanceContext";
import { COPY_KEYS, PORTAL_LOCALES, type PortalLocale } from "../../shared/portal/i18n";
import { usePortal } from "../../shared/portal/PortalContext";

interface CopyState {
  [locale: string]: {
    [key: string]: string;
  };
}

function initialCopy(source: Record<string, Record<string, string>>): CopyState {
  const result: CopyState = {};
  for (const locale of PORTAL_LOCALES) {
    result[locale] = {};
    for (const key of COPY_KEYS) {
      result[locale][key] = source?.[locale]?.[key] ?? "";
    }
  }
  return result;
}

function compactCopy(source: CopyState): Record<string, Record<string, string>> {
  const result: Record<string, Record<string, string>> = {};
  for (const locale of PORTAL_LOCALES) {
    const values: Record<string, string> = {};
    for (const key of COPY_KEYS) {
      const value = (source[locale]?.[key] ?? "").trim();
      if (value) {
        values[key] = value;
      }
    }
    if (Object.keys(values).length > 0) {
      result[locale] = values;
    }
  }
  return result;
}

/** M4-05 门户品牌/主题/文案配置面板：保存/重置走控制面 API，写 portal.config.* 审计。 */
export default function PortalAppearancePanel() {
  const { tenant, region, role, can } = usePortal();
  const { config, t } = useAppearance();
  const queryClient = useQueryClient();
  const canWrite = can("config:write");
  const context = { tenantId: tenant.id, regionId: region.id, role: role.id };

  const [brandName, setBrandName] = useState(config.brandName);
  const [logoText, setLogoText] = useState(config.logoText);
  const [primaryColor, setPrimaryColor] = useState(config.themePrimaryColor);
  const [headerBg, setHeaderBg] = useState(config.themeHeaderBg);
  const [siderBg, setSiderBg] = useState(config.themeSiderBg);
  const [defaultLocale, setDefaultLocale] = useState(config.defaultLocale);
  const [timezone, setTimezone] = useState(config.timezone);
  const [copy, setCopy] = useState<CopyState>(() => initialCopy(config.copy));
  const [notice, setNotice] = useState<string | null>(null);

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ["portal-config"] });
    void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
  };

  const saveMutation = useMutation({
    mutationFn: () => {
      const payload: PortalConfigUpdateInput = {
        brandName: brandName.trim(),
        logoText: logoText.trim(),
        themePrimaryColor: primaryColor.trim(),
        themeHeaderBg: headerBg.trim(),
        themeSiderBg: siderBg.trim(),
        defaultLocale,
        timezone: timezone.trim(),
        copy: compactCopy(copy),
      };
      return updatePortalConfig({ ...context, config: payload });
    },
    onSuccess: (saved) => {
      setNotice(`${t("portal.saved")} v${saved.version}`);
      message.success(t("portal.saved"));
      invalidate();
    },
    onError: (error) => {
      const text =
        error instanceof PortalValidationError
          ? tr("参数校验失败（422）：__p0__", { p0: error.message })
          : error instanceof PortalForbiddenError
            ? tr("无权限（403）：__p0__", { p0: error.message })
            : errorMessage(error, tr("门户配置保存失败"));
      message.error(text);
    },
  });

  const resetMutation = useMutation({
    mutationFn: () => resetPortalConfig(context),
    onSuccess: (saved) => {
      setBrandName(saved.brandName);
      setLogoText(saved.logoText);
      setPrimaryColor(saved.themePrimaryColor);
      setHeaderBg(saved.themeHeaderBg);
      setSiderBg(saved.themeSiderBg);
      setDefaultLocale(saved.defaultLocale);
      setTimezone(saved.timezone);
      setCopy(initialCopy(saved.copy));
      setNotice(`${t("portal.resetDone")} v${saved.version}`);
      message.success(t("portal.resetDone"));
      invalidate();
    },
    onError: (error) => message.error(errorMessage(error, tr("门户配置重置失败"))),
  });

  const setCopyValue = (locale: string, key: string, value: string) => {
    setCopy((current) => ({
      ...current,
      [locale]: { ...(current[locale] ?? {}), [key]: value },
    }));
  };

  return (
    <Card
      title={t("portal.title")}
      extra={<Typography.Text type="secondary">{`${t("portal.version")}: v${config.version}`}</Typography.Text>}
    >
      <Space direction="vertical" size="middle" style={{ width: "100%" }}>
        <Typography.Text type="secondary">{t("portal.description")}</Typography.Text>
        {!canWrite ? <Alert type="info" showIcon message={t("portal.readonly")} /> : null}
        {notice ? <Alert type="success" showIcon message={notice} /> : null}
        <div
          style={{
            display: "grid",
            gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))",
            gap: 12,
          }}
        >
          <label htmlFor="portal-brand-name" style={{ display: "grid", gap: 4 }}>
            <span>{t("portal.brandName")}</span>
            <Input
              id="portal-brand-name"
              value={brandName}
              maxLength={64}
              disabled={!canWrite}
              onChange={(event) => setBrandName(event.target.value)}
            />
          </label>
          <label htmlFor="portal-logo-text" style={{ display: "grid", gap: 4 }}>
            <span>{t("portal.logoText")}</span>
            <Input
              id="portal-logo-text"
              value={logoText}
              maxLength={16}
              disabled={!canWrite}
              onChange={(event) => setLogoText(event.target.value)}
            />
          </label>
          <label htmlFor="portal-primary-color" style={{ display: "grid", gap: 4 }}>
            <span>{t("portal.primaryColor")}</span>
            <Input
              id="portal-primary-color"
              value={primaryColor}
              disabled={!canWrite}
              onChange={(event) => setPrimaryColor(event.target.value)}
            />
          </label>
          <label htmlFor="portal-header-bg" style={{ display: "grid", gap: 4 }}>
            <span>{t("portal.headerBg")}</span>
            <Input
              id="portal-header-bg"
              value={headerBg}
              disabled={!canWrite}
              onChange={(event) => setHeaderBg(event.target.value)}
            />
          </label>
          <label htmlFor="portal-sider-bg" style={{ display: "grid", gap: 4 }}>
            <span>{t("portal.siderBg")}</span>
            <Input
              id="portal-sider-bg"
              value={siderBg}
              disabled={!canWrite}
              onChange={(event) => setSiderBg(event.target.value)}
            />
          </label>
          <label htmlFor="portal-default-locale" style={{ display: "grid", gap: 4 }}>
            <span>{t("portal.defaultLocale")}</span>
            <select
              id="portal-default-locale"
              value={defaultLocale}
              disabled={!canWrite}
              onChange={(event) => setDefaultLocale(event.target.value as PortalLocale)}
              style={{ height: 32, borderRadius: 6, padding: "0 8px" }}
            >
              {PORTAL_LOCALES.map((item) => (
                <option key={item} value={item}>
                  {item}
                </option>
              ))}
            </select>
          </label>
          <label htmlFor="portal-default-timezone" style={{ display: "grid", gap: 4 }}>
            <span>{t("portal.timezone")}</span>
            <Input
              id="portal-default-timezone"
              value={timezone}
              maxLength={64}
              disabled={!canWrite}
              onChange={(event) => setTimezone(event.target.value)}
            />
          </label>
        </div>
        <Typography.Text strong>{t("portal.copy")}</Typography.Text>
        <div
          style={{
            display: "grid",
            gridTemplateColumns: "repeat(auto-fit, minmax(280px, 1fr))",
            gap: 12,
          }}
        >
          {PORTAL_LOCALES.map((locale) =>
            COPY_KEYS.map((key) => (
              <label
                key={`${locale}-${key}`}
                htmlFor={`portal-copy-${locale}-${key}`}
                style={{ display: "grid", gap: 4 }}
              >
                <span>
                  {locale} · {t(`portal.copyKey.${key}`)}
                </span>
                <Input
                  id={`portal-copy-${locale}-${key}`}
                  value={copy[locale]?.[key] ?? ""}
                  maxLength={200}
                  disabled={!canWrite}
                  onChange={(event) => setCopyValue(locale, key, event.target.value)}
                />
              </label>
            )),
          )}
        </div>
        <Space wrap>
          <Button
            type="primary"
            disabled={!canWrite}
            loading={saveMutation.isPending}
            onClick={() => saveMutation.mutate()}
          >
            {t("portal.save")}
          </Button>
          <Button
            disabled={!canWrite}
            loading={resetMutation.isPending}
            onClick={() => resetMutation.mutate()}
          >
            {t("portal.reset")}
          </Button>
        </Space>
      </Space>
    </Card>
  );
}
