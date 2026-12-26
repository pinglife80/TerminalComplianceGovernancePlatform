import { tr } from "../../shared/portal/text";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Card, Input, Space, Tag, Typography, message } from "antd";
import { useState } from "react";
import {
  listPortalConfigVersions,
  previewPortalConfig,
  publishPortalConfigDraft,
  resetPortalConfig,
  rollbackPortalConfig,
  savePortalConfigDraft,
  updatePortalConfig,
  type PortalConfig,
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

const NOTIFICATION_TEMPLATE_KEYS = [
  "alert.subject",
  "alert.body",
  "action.subject",
  "action.body",
  "report.subject",
  "report.body",
  "digest.subject",
  "digest.body",
];

const GLOSSARY_KEYS = [
  "device",
  "region",
  "tenant",
  "alert",
  "enforcement",
  "compliance_result",
  "false_positive",
  "policy",
  "rule",
  "config_version",
  "model",
];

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

function initialMap(keys: string[], source: Record<string, string> | undefined): Record<string, string> {
  const result: Record<string, string> = {};
  for (const key of keys) {
    result[key] = source?.[key] ?? "";
  }
  return result;
}

function compactMap(keys: string[], source: Record<string, string>): Record<string, string> {
  const result: Record<string, string> = {};
  for (const key of keys) {
    const value = (source[key] ?? "").trim();
    if (value) {
      result[key] = value;
    }
  }
  return result;
}

/** M4-05/G-13 门户品牌/主题/文案/通知模板/术语表配置面板：即时保存/重置与草稿预览发布回滚版本流。 */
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
  const [templates, setTemplates] = useState<Record<string, string>>(() =>
    initialMap(NOTIFICATION_TEMPLATE_KEYS, config.notificationTemplates),
  );
  const [glossary, setGlossary] = useState<Record<string, string>>(() =>
    initialMap(GLOSSARY_KEYS, config.glossary),
  );
  const [notice, setNotice] = useState<string | null>(null);
  const [previewFields, setPreviewFields] = useState<string[] | null>(null);

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ["portal-config"] });
    void queryClient.invalidateQueries({ queryKey: ["portal-config-versions"] });
    void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
  };

  const applySaved = (saved: PortalConfig) => {
    setBrandName(saved.brandName);
    setLogoText(saved.logoText);
    setPrimaryColor(saved.themePrimaryColor);
    setHeaderBg(saved.themeHeaderBg);
    setSiderBg(saved.themeSiderBg);
    setDefaultLocale(saved.defaultLocale);
    setTimezone(saved.timezone);
    setCopy(initialCopy(saved.copy));
    setTemplates(initialMap(NOTIFICATION_TEMPLATE_KEYS, saved.notificationTemplates));
    setGlossary(initialMap(GLOSSARY_KEYS, saved.glossary));
  };

  const buildPayload = (): PortalConfigUpdateInput => ({
    brandName: brandName.trim(),
    logoText: logoText.trim(),
    themePrimaryColor: primaryColor.trim(),
    themeHeaderBg: headerBg.trim(),
    themeSiderBg: siderBg.trim(),
    defaultLocale,
    timezone: timezone.trim(),
    copy: compactCopy(copy),
    notificationTemplates: compactMap(NOTIFICATION_TEMPLATE_KEYS, templates),
    glossary: compactMap(GLOSSARY_KEYS, glossary),
  });

  const failureText = (error: unknown, fallback: string) =>
    error instanceof PortalValidationError
      ? tr("参数校验失败（422）：__p0__", { p0: error.message })
      : error instanceof PortalForbiddenError
        ? tr("无权限（403）：__p0__", { p0: error.message })
        : errorMessage(error, fallback);

  const saveMutation = useMutation({
    mutationFn: () => updatePortalConfig({ ...context, config: buildPayload() }),
    onSuccess: (saved) => {
      setNotice(`${t("portal.saved")} v${saved.version}`);
      message.success(t("portal.saved"));
      setPreviewFields(null);
      invalidate();
    },
    onError: (error) => message.error(failureText(error, tr("门户配置保存失败"))),
  });

  const draftMutation = useMutation({
    mutationFn: () => savePortalConfigDraft({ ...context, config: buildPayload() }),
    onSuccess: (draft) => {
      setNotice(`${t("portal.draftSaved")} v${draft.version}`);
      message.success(`${t("portal.draftSaved")} v${draft.version}`);
      setPreviewFields(null);
      invalidate();
    },
    onError: (error) => message.error(failureText(error, tr("草稿保存失败"))),
  });

  const previewMutation = useMutation({
    mutationFn: () => previewPortalConfig({ ...context, config: buildPayload() }),
    onSuccess: (preview) => {
      setPreviewFields(preview.changedFields);
      setNotice(
        preview.changedFields.length === 0
          ? t("portal.previewEmpty")
          : `${t("portal.previewResult")} ${preview.changedFields.join(", ")}`,
      );
    },
    onError: (error) => message.error(failureText(error, tr("预览校验失败"))),
  });

  const versionsQuery = useQuery({
    queryKey: ["portal-config-versions", tenant.id, region.id, role.id],
    queryFn: () => listPortalConfigVersions(context),
    enabled: true,
    retry: false,
  });

  const publishMutation = useMutation({
    mutationFn: (version: number) => publishPortalConfigDraft({ ...context, version }),
    onSuccess: (saved) => {
      applySaved(saved);
      setNotice(`${t("portal.published")} v${saved.version}`);
      message.success(`${t("portal.published")} v${saved.version}`);
      invalidate();
    },
    onError: (error) => message.error(failureText(error, tr("草稿发布失败"))),
  });

  const rollbackMutation = useMutation({
    mutationFn: (targetVersion: number) =>
      rollbackPortalConfig({ ...context, targetVersion, reason: "portal-rollback" }),
    onSuccess: (saved) => {
      applySaved(saved);
      setNotice(`${t("portal.rolledBack")} v${saved.version}`);
      message.success(`${t("portal.rolledBack")} v${saved.version}`);
      invalidate();
    },
    onError: (error) => message.error(failureText(error, tr("配置回滚失败"))),
  });

  const resetMutation = useMutation({
    mutationFn: () => resetPortalConfig(context),
    onSuccess: (saved) => {
      applySaved(saved);
      setNotice(`${t("portal.resetDone")} v${saved.version}`);
      message.success(t("portal.resetDone"));
      setPreviewFields(null);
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

  const versions = versionsQuery.data ?? [];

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
        <Typography.Text strong>{t("portal.notificationTemplates")}</Typography.Text>
        <div
          style={{
            display: "grid",
            gridTemplateColumns: "repeat(auto-fit, minmax(280px, 1fr))",
            gap: 12,
          }}
        >
          {NOTIFICATION_TEMPLATE_KEYS.map((key) => (
            <label
              key={`template-${key}`}
              htmlFor={`portal-template-${key}`}
              style={{ display: "grid", gap: 4 }}
            >
              <span>
                {t("portal.notificationTemplates")} · {key}
              </span>
              <Input
                id={`portal-template-${key}`}
                value={templates[key] ?? ""}
                maxLength={500}
                disabled={!canWrite}
                onChange={(event) =>
                  setTemplates((current) => ({ ...current, [key]: event.target.value }))
                }
              />
            </label>
          ))}
        </div>
        <Typography.Text strong>{t("portal.glossary")}</Typography.Text>
        <div
          style={{
            display: "grid",
            gridTemplateColumns: "repeat(auto-fit, minmax(280px, 1fr))",
            gap: 12,
          }}
        >
          {GLOSSARY_KEYS.map((key) => (
            <label
              key={`glossary-${key}`}
              htmlFor={`portal-glossary-${key}`}
              style={{ display: "grid", gap: 4 }}
            >
              <span>
                {t("portal.glossary")} · {key}
              </span>
              <Input
                id={`portal-glossary-${key}`}
                value={glossary[key] ?? ""}
                maxLength={200}
                disabled={!canWrite}
                onChange={(event) =>
                  setGlossary((current) => ({ ...current, [key]: event.target.value }))
                }
              />
            </label>
          ))}
        </div>
        <Space wrap>
          <Button disabled={!canWrite} loading={draftMutation.isPending} onClick={() => draftMutation.mutate()}>
            {t("portal.saveDraft")}
          </Button>
          <Button disabled={!canWrite} loading={previewMutation.isPending} onClick={() => previewMutation.mutate()}>
            {t("portal.preview")}
          </Button>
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
        {previewFields && previewFields.length > 0 ? (
          <Space wrap size={[4, 4]}>
            <Typography.Text>{t("portal.previewResult")}</Typography.Text>
            {previewFields.map((field) => (
              <Tag key={field}>{field}</Tag>
            ))}
          </Space>
        ) : null}
        {versions.length > 0 ? (
          <Space direction="vertical" size="small" style={{ width: "100%" }}>
            <Typography.Text strong>{t("portal.versions")}</Typography.Text>
            {versions.map((item) => (
              <div key={item.version} data-testid={`portal-version-${item.version}`}>
                <Space wrap>
                  <Typography.Text code>{`v${item.version}`}</Typography.Text>
                  <Tag>{t(`portal.versionStatus.${item.status}`)}</Tag>
                  <Typography.Text type="secondary">{item.createdBy}</Typography.Text>
                  {canWrite && item.status === "DRAFT" ? (
                    <Button
                      size="small"
                      loading={publishMutation.isPending}
                      onClick={() => publishMutation.mutate(item.version)}
                    >
                      {`${t("portal.publish")} v${item.version}`}
                    </Button>
                  ) : null}
                  {canWrite && item.status !== "DRAFT" && item.version !== config.version ? (
                    <Button
                      size="small"
                      loading={rollbackMutation.isPending}
                      onClick={() => rollbackMutation.mutate(item.version)}
                    >
                      {`${t("portal.rollback")} v${item.version}`}
                    </Button>
                  ) : null}
                </Space>
              </div>
            ))}
          </Space>
        ) : null}
      </Space>
    </Card>
  );
}
