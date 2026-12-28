import { localized, tr } from "../../shared/portal/text";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { App,
  Alert,
  Button,
  Card,
  Checkbox,
  Descriptions,
  Input,
  Modal,
  Space,
  Tag,
  Typography,
  message,
 } from "antd";
import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import {
  createList,
  exportListEntries,
  importListEntries,
  listListEntries,
  listLists,
  reclaimLists,
  revokeListEntries,
  rotateListDek,
  unblockListEntry,
  type ListEntry,
  type ListEntryState,
  type ListFormat,
  type ListImportMode,
  type ListImportReport,
  type ListMatchType,
  type ListRecord,
  type ListState,
} from "../../shared/api/bffClient";
import {
  PortalConflictError,
  PortalForbiddenError,
  PortalTimeoutError,
  PortalUnavailableError,
  PortalValidationError,
  errorMessage,
} from "../../shared/api/errors";
import { AsyncPage, PageLoading } from "../../shared/components/AsyncStates";
import { ApiErrorNotice } from "../../shared/components/ApiErrorNotice";
import { AuditHint } from "../../shared/components/AuditHint";
import { confirmDanger } from "../../shared/components/DangerConfirm";
import { useDebouncedValue } from "../../shared/hooks/useDebouncedValue";
import { useUnsavedChanges } from "../../shared/hooks/useUnsavedChanges";
import { useUrlQueryState } from "../../shared/hooks/useUrlQueryState";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { FilterSelect } from "../../shared/components/FilterSelect";
import { InfoNotice } from "../../shared/components/InfoNotice";
import { PageHeader } from "../../shared/components/PageHeader";
import { formatDateTime, truncateHash } from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const PAGE_SIZE = 20;

const MATCH_TYPE_LABELS: Record<ListMatchType, string> = localized({
  EXACT: "精确匹配",
  WILDCARD: "通配符",
  REGEX: "正则",
  CIDR: "CIDR",
});

const LIST_STATE_LABELS: Record<ListState, string> = localized({
  ACTIVE: "生效中",
  EXPIRED: "已到期",
  DISABLED: "已禁用",
});

const LIST_STATE_COLORS: Record<ListState, string> = {
  ACTIVE: "success",
  EXPIRED: "default",
  DISABLED: "red",
};

const ENTRY_STATE_LABELS: Record<ListEntryState, string> = localized({
  ACTIVE: "生效中",
  EXPIRED: "已到期",
  DISABLED: "已解封/禁用",
});

const ENTRY_STATE_COLORS: Record<ListEntryState, string> = {
  ACTIVE: "success",
  EXPIRED: "default",
  DISABLED: "red",
};

const STATE_OPTIONS = localized((Object.keys(LIST_STATE_LABELS) as ListState[]).map((value) => ({
  value,
  label: `${LIST_STATE_LABELS[value]}（${value}）`,
})));

const MATCH_TYPE_OPTIONS = localized((Object.keys(MATCH_TYPE_LABELS) as ListMatchType[]).map(
  (value) => ({ value, label: `${MATCH_TYPE_LABELS[value]}（${value}）` }),
));

const FORMAT_OPTIONS: { value: ListFormat; label: string }[] = [
  { value: "CSV", label: "CSV" },
  { value: "TSV", label: "TSV" },
  { value: "JSON", label: "JSON" },
  { value: "XLSX", label: "Excel（XLSX，base64）" },
];

const MODE_OPTIONS: { value: ListImportMode; label: string }[] = localized([
  { value: "CREATE", label: "仅创建（CREATE）" },
  { value: "UPDATE", label: "更新（UPDATE）" },
  { value: "SKIP", label: "跳过已存在（SKIP）" },
]);

function downloadCsv(filename: string, content: string) {
  if (typeof document === "undefined" || typeof URL.createObjectURL !== "function") {
    return;
  }
  try {
    const blob = new Blob([content], { type: "text/csv;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = filename;
    anchor.style.display = "none";
    document.body.appendChild(anchor);
    anchor.click();
    document.body.removeChild(anchor);
    URL.revokeObjectURL(url);
  } catch {
    // 测试/受限运行环境不支持 Blob 下载时忽略下载触发，导出提示仍保留。
  }
}

function errorText(error: unknown, fallback: string): string {
  if (error instanceof PortalConflictError) {
    return tr("状态冲突（409）：__p0__", { p0: error.message });
  }
  if (error instanceof PortalForbiddenError) {
    return tr("无权限或超出名单区域作用域（403）：__p0__", { p0: error.message });
  }
  if (error instanceof PortalValidationError) {
    return tr("参数或内容校验失败（422）：__p0__", { p0: error.message });
  }
  if (error instanceof PortalUnavailableError) {
    return tr("名单服务暂不可用（503）：__p0__，可使用相同幂等键重试。", { p0: error.message });
  }
  if (error instanceof PortalTimeoutError) {
    return tr("名单请求超时（504），请稍后重试。");
  }
  return errorMessage(error, fallback);
}

function formatWindow(
  effectiveFrom: string | null | undefined,
  effectiveUntil: string | null | undefined,
  expireAt?: string | null,
): string {
  if (!effectiveFrom && !effectiveUntil && !expireAt) {
    return tr("长期有效");
  }
  const parts: string[] = [];
  if (effectiveFrom) {
    parts.push(tr("起 __p0__", { p0: formatDateTime(effectiveFrom) }));
  }
  if (effectiveUntil) {
    parts.push(tr("止 __p0__", { p0: formatDateTime(effectiveUntil) }));
  }
  if (expireAt) {
    parts.push(tr("到期 __p0__", { p0: formatDateTime(expireAt) }));
  }
  return parts.join(" / ");
}

interface CreateFormState {
  name: string;
  matchType: ListMatchType;
  targetRegions: string[];
  source: string;
  description: string;
  effectiveFrom: string;
  effectiveUntil: string;
  expireAt: string;
}

function initialCreateForm(regionId: string): CreateFormState {
  return {
    name: "",
    matchType: "EXACT",
    targetRegions: [regionId],
    source: "MANUAL",
    description: "",
    effectiveFrom: "",
    effectiveUntil: "",
    expireAt: "",
  };
}

export default function ListsPage() {
  const { modal } = App.useApp();
  const { tenant, region, regions, role, can } = usePortal();
  const queryClient = useQueryClient();
  const canRead = can("list:read");
  const canWrite = can("list:write");

  const urlState = useUrlQueryState();
  const page = urlState.getNumber("page", 1);
  const stateFilter = (urlState.get("state") as ListState | undefined) ?? undefined;
  const nameFilter = urlState.get("name") ?? "";
  const [nameInput, setNameInput] = useState(nameFilter);
  const debouncedName = useDebouncedValue(nameInput, 300);
  const setPage = (next: number) => urlState.set("page", next > 1 ? next : undefined);
  const setStateFilter = (next: ListState | undefined) =>
    urlState.setMany({ state: next, page: undefined });
  const setNameFilter = (next: string) => setNameInput(next);
  useEffect(() => {
    const normalized = debouncedName.trim();
    if ((urlState.get("name") ?? "") !== normalized) {
      urlState.setMany({ name: normalized || undefined, page: undefined });
    }
  }, [debouncedName, urlState]);
  const [selectedList, setSelectedList] = useState<ListRecord | null>(null);
  const [entriesPage, setEntriesPage] = useState(1);
  const [notice, setNotice] = useState<string | null>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [createForm, setCreateForm] = useState<CreateFormState>(() => initialCreateForm(region.id));
  const [createError, setCreateError] = useState<unknown | null>(null);

  const [importOpen, setImportOpen] = useState(false);
  const [importFormat, setImportFormat] = useState<ListFormat>("CSV");
  const [importMode, setImportMode] = useState<ListImportMode>("CREATE");
  const [importContent, setImportContent] = useState("");
  const [importReport, setImportReport] = useState<ListImportReport | null>(null);
  const [importError, setImportError] = useState<unknown | null>(null);

  const [unblockOpen, setUnblockOpen] = useState(false);
  const [unblockEntryId, setUnblockEntryId] = useState("");
  const [unblockValue, setUnblockValue] = useState("");
  const [unblockReason, setUnblockReason] = useState("");
  const [unblockError, setUnblockError] = useState<unknown | null>(null);

  const [revokeOpen, setRevokeOpen] = useState(false);
  const [revokeAll, setRevokeAll] = useState(false);
  const [revokeEntryIds, setRevokeEntryIds] = useState("");
  const [revokeReason, setRevokeReason] = useState("");
  const [revokeError, setRevokeError] = useState<unknown | null>(null);
  useUnsavedChanges(createOpen || importOpen || unblockOpen || revokeOpen);

  const context = { tenantId: tenant.id, regionId: region.id, role: role.id };

  const listsQuery = useQuery({
    queryKey: ["lists", tenant.id, region.id, role.id, page, stateFilter, nameFilter],
    queryFn: () =>
      listLists({
        ...context,
        page,
        pageSize: PAGE_SIZE,
        state: stateFilter,
        name: nameFilter,
      }),
    enabled: canRead,
  });

  const entriesQuery = useQuery({
    queryKey: ["list-entries", tenant.id, region.id, role.id, selectedList?.listId, entriesPage],
    queryFn: () =>
      listListEntries({
        ...context,
        listId: selectedList?.listId ?? "",
        page: entriesPage,
        pageSize: PAGE_SIZE,
      }),
    enabled: canRead && Boolean(selectedList),
  });

  const invalidateAll = () => {
    void queryClient.invalidateQueries({ queryKey: ["lists"] });
    void queryClient.invalidateQueries({ queryKey: ["list-entries"] });
    void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
  };

  const createMutation = useMutation({
    mutationFn: () =>
      createList({
        ...context,
        name: createForm.name.trim(),
        matchType: createForm.matchType,
        targetRegions: createForm.targetRegions,
        source: createForm.source.trim() || "MANUAL",
        description: createForm.description.trim(),
        effectiveFrom: createForm.effectiveFrom.trim(),
        effectiveUntil: createForm.effectiveUntil.trim(),
        expireAt: createForm.expireAt.trim(),
      }),
    onSuccess: (outcome) => {
      const created = outcome.data;
      setCreateOpen(false);
      setCreateError(null);
      setCreateForm(initialCreateForm(region.id));
      setSelectedList(created);
      setEntriesPage(1);
      setNotice(
        tr("名单 __p0__（__p1__）已创建，目标区域 __p2__ 个，版本 v__p3__。", { p0: created.name, p1: created.listId, p2: created.targetRegions.length, p3: created.version }),
      );
      message.success(tr("名单已创建"));
      invalidateAll();
    },
    onError: (error) => {
      setCreateError(error);
      message.error(errorText(error, tr("名单创建失败")));
    },
  });

  const importMutation = useMutation({
    mutationFn: (listId: string) =>
      importListEntries({
        ...context,
        listId,
        format: importFormat,
        mode: importMode,
        content: importContent,
      }),
    onSuccess: (outcome) => {
      setImportReport(outcome.data);
      setImportError(null);
      setNotice(
        tr("名单 __p0__ 导入完成：总计 __p1__，创建 __p2__，更新 __p3__，跳过 __p4__，失败 __p5__（回执 __p6__）。", { p0: outcome.data.listId, p1: outcome.data.total, p2: outcome.data.created, p3: outcome.data.updated, p4: outcome.data.skipped, p5: outcome.data.failed, p6: outcome.data.reportId }),
      );
      message.success(
        outcome.data.failed > 0 ? tr("导入完成，有 __p0__ 行失败", { p0: outcome.data.failed }) : tr("导入完成"),
      );
      invalidateAll();
    },
    onError: (error) => {
      setImportError(error);
      message.error(errorText(error, tr("导入失败")));
    },
  });

  const unblockMutation = useMutation({
    mutationFn: (listId: string) =>
      unblockListEntry({
        ...context,
        listId,
        entryId: unblockEntryId.trim() || undefined,
        value: unblockValue.trim() || undefined,
        reason: unblockReason,
      }),
    onSuccess: (outcome, listId) => {
      setUnblockOpen(false);
      setUnblockError(null);
      setNotice(
        tr("名单 __p0__ 解封完成：条目 __p1__，影响区域副本 __p2__ 个，当前状态 __p3__，名单版本 v__p4__。", { p0: listId, p1: outcome.data.entryId, p2: outcome.data.updated, p3: outcome.data.state, p4: outcome.data.version }),
      );
      message.success(tr("解封已生效"));
      invalidateAll();
    },
    onError: (error) => {
      setUnblockError(error);
      message.error(errorText(error, tr("解封失败")));
    },
  });

  const revokeMutation = useMutation({
    mutationFn: (listId: string) =>
      revokeListEntries({
        ...context,
        listId,
        all: revokeAll,
        entryIds: revokeAll
          ? undefined
          : revokeEntryIds
              .split(/[\n,，]+/)
              .map((item) => item.trim())
              .filter(Boolean),
        reason: revokeReason,
      }),
    onSuccess: (outcome, listId) => {
      setRevokeOpen(false);
      setRevokeError(null);
      setNotice(
        tr("名单 __p0__ 批量撤销完成：模式 __p1__，请求 __p2__ 条，撤销副本 __p3__ 个，名单版本 v__p4__。", { p0: listId, p1: outcome.data.mode, p2: outcome.data.requested, p3: outcome.data.revoked, p4: outcome.data.version }),
      );
      message.success(tr("批量撤销已生效"));
      invalidateAll();
    },
    onError: (error) => {
      setRevokeError(error);
      message.error(errorText(error, tr("批量撤销失败")));
    },
  });

  const rotateMutation = useMutation({
    mutationFn: (listId: string) => rotateListDek({ ...context, listId }),
    onSuccess: (outcome) => {
      setNotice(
        tr("名单 __p0__ DEK 已轮换到 v__p1__，名单版本 v__p2__，目标区域 __p3__ 个；历史条目仍按旧 DEK 版本可读。", { p0: outcome.data.listId, p1: outcome.data.dekVersion, p2: outcome.data.listVersion, p3: outcome.data.regions.length }),
      );
      message.success(tr("DEK 轮换完成"));
      invalidateAll();
    },
    onError: (error) => message.error(errorText(error, tr("DEK 轮换失败"))),
  });

  const exportMutation = useMutation({
    mutationFn: (listId: string) => exportListEntries({ ...context, listId }),
    onSuccess: (csv, listId) => {
      downloadCsv(`list-${listId}-masked.csv`, csv);
      const rows = Math.max(0, csv.trim().split(/\r?\n/).length - 1);
      setNotice(tr("名单 __p0__ 已导出脱敏 CSV：__p1__ 行（仅脱敏占位与 HMAC，导出行为已写审计）。", { p0: listId, p1: rows }));
      message.success(tr("名单 CSV 已导出（脱敏）"));
    },
    onError: (error) => message.error(errorText(error, tr("名单导出失败"))),
  });

  const reclaimMutation = useMutation({
    mutationFn: () => reclaimLists(context),
    onSuccess: (outcome) => {
      setNotice(
        tr("到期回收完成：过期条目 __p0__ 条，过期名单 __p1__ 个。", { p0: outcome.data.expiredEntries, p1: outcome.data.expiredLists }),
      );
      message.success(tr("到期回收完成"));
      invalidateAll();
    },
    onError: (error) => message.error(errorText(error, tr("到期回收失败"))),
  });

  const submitCreate = () => {
    if (!createForm.name.trim()) {
      setCreateError(tr("请填写名单名称（1-128 字符）。"));
      return;
    }
    if (createForm.name.trim().length > 128) {
      setCreateError(tr("名单名称不能超过 128 字符。"));
      return;
    }
    if (createForm.targetRegions.length === 0) {
      setCreateError(tr("至少选择一个目标区域。"));
      return;
    }
    for (const [field, label] of [
      [createForm.effectiveFrom, tr("生效开始时间")],
      [createForm.effectiveUntil, tr("生效结束时间")],
      [createForm.expireAt, tr("到期时间")],
    ] as const) {
      if (field.trim() && Number.isNaN(Date.parse(field.trim()))) {
        setCreateError(tr("__p0__ 必须为合法 RFC3339 时间。", { p0: label }));
        return;
      }
    }
    if (
      createForm.effectiveFrom.trim() &&
      createForm.effectiveUntil.trim() &&
      Date.parse(createForm.effectiveFrom.trim()) >= Date.parse(createForm.effectiveUntil.trim())
    ) {
      setCreateError(tr("生效开始时间必须早于结束时间。"));
      return;
    }
    setCreateError(null);
    createMutation.mutate();
  };

  const submitImport = () => {
    if (!selectedList) {
      return;
    }
    if (!importContent.trim()) {
      setImportError(tr("请填写导入内容；XLSX 需提供 base64 编码（支持 data URL 前缀）。"));
      return;
    }
    setImportError(null);
    setImportReport(null);
    importMutation.mutate(selectedList.listId);
  };

  const submitUnblock = () => {
    if (!selectedList) {
      return;
    }
    if (!unblockEntryId.trim() && !unblockValue.trim()) {
      setUnblockError(tr("entryId 与 value 至少填写一个；优先按 entryId 解封。"));
      return;
    }
    if (!unblockReason.trim()) {
      setUnblockError(tr("请填写解封原因（1-500 字符），原因会写入审计。"));
      return;
    }
    if (unblockReason.trim().length > 500) {
      setUnblockError(tr("解封原因不能超过 500 字符。"));
      return;
    }
    setUnblockError(null);
    unblockMutation.mutate(selectedList.listId);
  };

  const submitRevoke = () => {
    if (!selectedList) {
      return;
    }
    const entryIds = revokeEntryIds
      .split(/[\n,，]+/)
      .map((item) => item.trim())
      .filter(Boolean);
    if (!revokeAll && entryIds.length === 0) {
      setRevokeError(tr("请选择撤销全部 ACTIVE 条目，或填写至少一个条目 ID。"));
      return;
    }
    if (!revokeReason.trim()) {
      setRevokeError(tr("请填写撤销原因（1-500 字符），原因会写入审计。"));
      return;
    }
    if (revokeReason.trim().length > 500) {
      setRevokeError(tr("撤销原因不能超过 500 字符。"));
      return;
    }
    setRevokeError(null);
    revokeMutation.mutate(selectedList.listId);
  };

  const openRevoke = () => {
    setRevokeAll(false);
    setRevokeEntryIds("");
    setRevokeReason("");
    setRevokeError(null);
    setRevokeOpen(true);
  };

  const openImport = () => {
    setImportFormat("CSV");
    setImportMode("CREATE");
    setImportContent("value,matchType,source\n203.0.113.9,EXACT,IMPORT\n");
    setImportReport(null);
    setImportError(null);
    setImportOpen(true);
  };

  const openUnblock = (entry?: ListEntry) => {
    setUnblockEntryId(entry?.entryId ?? "");
    setUnblockValue("");
    setUnblockReason("");
    setUnblockError(null);
    setUnblockOpen(true);
  };

  const regionName = (regionId: string) =>
    regions.find((item) => item.id === regionId)?.name ?? regionId;

  const listColumns: DataTableColumn<ListRecord>[] = [
    {
      key: "name",
      title: tr("名单名称 / ID"),
      width: 220,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Typography.Text strong>{record.name}</Typography.Text>
          <Typography.Text code>{record.listId}</Typography.Text>
        </Space>
      ),
    },
    {
      key: "matchType",
      title: tr("匹配类型"),
      width: 110,
      render: (record) => MATCH_TYPE_LABELS[record.matchType] ?? record.matchType,
    },
    {
      key: "targetRegions",
      title: tr("目标区域"),
      width: 200,
      render: (record) =>
        record.targetRegions.length > 0
          ? record.targetRegions.map((id) => regionName(id)).join("、")
          : "—",
    },
    {
      key: "state",
      title: tr("状态"),
      width: 100,
      render: (record) => (
        <Tag color={LIST_STATE_COLORS[record.state]}>{LIST_STATE_LABELS[record.state]}</Tag>
      ),
    },
    {
      key: "version",
      title: tr("版本 / DEK"),
      width: 110,
      render: (record) => `v${record.version} / DEK v${record.currentDekVersion}`,
    },
    {
      key: "window",
      title: tr("生效窗口 / 到期"),
      width: 230,
      render: (record) =>
        formatWindow(record.effectiveFrom, record.effectiveUntil, record.expireAt),
    },
    {
      key: "updatedAt",
      title: tr("更新时间"),
      width: 190,
      render: (record) => formatDateTime(record.updatedAt),
    },
    {
      key: "actions",
      title: tr("操作"),
      width: 210,
      render: (record) => (
        <Space size={4} wrap>
          <Button
            size="small"
            type={selectedList?.listId === record.listId ? "primary" : "default"}
            onClick={() => {
              setSelectedList(record);
              setEntriesPage(1);
            }}
          >
            {tr("条目与导入")}</Button>
          <Button
            size="small"
            disabled={!canWrite}
            onClick={() => {
              setSelectedList(record);
              openUnblock();
            }}
          >
            {tr("解封")}</Button>
        </Space>
      ),
    },
  ];

  const entryColumns: DataTableColumn<ListEntry>[] = [
    {
      key: "value",
      title: tr("条目值（脱敏占位）"),
      width: 170,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Typography.Text>{record.valueMasked}</Typography.Text>
          <Typography.Text type="secondary" title={record.valueHmac}>
            HMAC {truncateHash(record.valueHmac)}
          </Typography.Text>
        </Space>
      ),
    },
    {
      key: "matchType",
      title: tr("匹配类型"),
      width: 100,
      render: (record) => MATCH_TYPE_LABELS[record.matchType] ?? record.matchType,
    },
    {
      key: "state",
      title: tr("状态"),
      width: 120,
      render: (record) => (
        <Tag color={ENTRY_STATE_COLORS[record.state]}>
          {ENTRY_STATE_LABELS[record.state] ?? record.state}
        </Tag>
      ),
    },
    {
      key: "source",
      title: tr("来源"),
      width: 110,
      render: (record) => record.source,
    },
    {
      key: "dekVersion",
      title: tr("DEK 版本"),
      width: 90,
      render: (record) => `v${record.dekVersion}`,
    },
    {
      key: "window",
      title: tr("生效窗口 / 到期"),
      width: 220,
      render: (record) =>
        formatWindow(record.effectiveFrom, record.effectiveUntil, record.expireAt),
    },
    {
      key: "actions",
      title: tr("操作"),
      width: 100,
      render: (record) => (
        <Button size="small" disabled={!canWrite || record.state !== "ACTIVE"} onClick={() => openUnblock(record)}>
          {tr("解封")}</Button>
      ),
    },
  ];

  const reportErrorColumns: DataTableColumn<ListImportReport["errors"][number]>[] = [
    {
      key: "row",
      title: tr("行号"),
      width: 80,
      render: (record) => record.row,
    },
    {
      key: "field",
      title: tr("字段"),
      width: 120,
      render: (record) => record.field,
    },
    {
      key: "reason",
      title: tr("失败原因"),
      render: (record) => record.reason,
    },
  ];

  const lists = listsQuery.data?.items ?? [];
  const total = listsQuery.data?.total ?? 0;
  const entries = entriesQuery.data?.items ?? [];
  const entriesTotal = entriesQuery.data?.total ?? 0;
  const loading = listsQuery.isLoading;
  const error = listsQuery.error;
  const empty = !loading && !error && total === 0;
  const canaryHint = canWrite
    ? tr("名单变更（创建、导入、解封、DEK 轮换、到期回收）会写入控制面审计 list.* 与区域审计哈希链；导出仅含脱敏占位与 HMAC（list:read，写 list.export 审计），导入内容仅用于加密入库，不回显明文。")
    : tr("当前角色只读：查看名单与导出脱敏 CSV 需要 list:read，创建、导入、解封、DEK 轮换与到期回收需要 list:write（OPERATOR/ADMIN）。");

  return (
    <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.lists"
        description={tr("名单定义、批量导入错误回执、自动拉黑/解封、生效窗口与跨域信封加密（仅展示脱敏占位与 HMAC）。当前区域：__p0__。", { p0: region.name })}
        extra={
          <Space wrap>
            <Button
              onClick={() => {
                void listsQuery.refetch();
                if (selectedList) {
                  void entriesQuery.refetch();
                }
              }}
              disabled={!canRead}
            >
              {tr("刷新")}</Button>
            <Button
              disabled={!canWrite}
              loading={reclaimMutation.isPending}
              onClick={() =>
                confirmDanger(modal, {
                  title: tr("确认执行到期回收？"),
                  impact: tr("将回收已到期条目与过期名单并写入审计，操作可重复执行。"),
                  auditAction: "list.reclaim",
                  okText: tr("确认回收"),
                  onConfirm: async () => {
                    await reclaimMutation.mutateAsync();
                  },
                })
              }
            >
              {tr("到期回收")}</Button>
            <Button
              type="primary"
              disabled={!canWrite}
              onClick={() => {
                setCreateForm(initialCreateForm(region.id));
                setCreateError(null);
                setCreateOpen(true);
              }}
            >
              {tr("新建名单")}</Button>
          </Space>
        }
      />

      <InfoNotice title={tr("名单审计与数据边界")}>
        <Space orientation="vertical" size={2}>
          <span>{canaryHint}</span>
          <Link to="/audit?action=list.create">{tr("在审计查询中查看 list.* 记录")}</Link>
        </Space>
      </InfoNotice>

      {!canWrite && canRead ? (
        <Alert
          type="warning"
          showIcon
          title={tr("当前角色只读")}
          description={tr("创建、导入、解封、DEK 轮换与到期回收需要 list:write 权限，请切换到“区域运营”或“中心管理员”后操作。")}
        />
      ) : null}

      {notice ? (
        <Alert type="success" showIcon closable title={tr("最近一次名单操作")} description={notice} onClose={() => setNotice(null)} />
      ) : null}

      <Card size="small" title={tr("名单列表与筛选")}>
        <Space wrap size={12} style={{ marginBottom: 12 }}>
          <Space orientation="vertical" size={2}>
            <span>{tr("状态筛选")}</span>
            <FilterSelect
              ariaLabel={tr("名单状态筛选")}
              placeholder={tr("全部状态")}
              value={stateFilter}
              options={STATE_OPTIONS}
              onChange={(value) => {
                setStateFilter(value as ListState | undefined);
                setPage(1);
              }}
              width={180}
            />
          </Space>
          <Space orientation="vertical" size={2}>
            <span>{tr("名称过滤")}</span>
            <Input
              aria-label={tr("名单名称过滤")}
              value={nameFilter}
              onChange={(event) => {
                setNameFilter(event.target.value);
                setPage(1);
              }}
              placeholder={tr("输入名单名称")}
              style={{ width: 220 }}
              allowClear
            />
          </Space>
        </Space>

        <AsyncPage
          loading={loading}
          error={error}
          forbidden={!canRead}
          forbiddenTitle={tr("无权限访问名单管理")}
          loadingLabel={tr("正在加载名单与脱敏条目…")}
          empty={empty}
          emptyTitle={tr("当前数据范围暂无名单")}
          emptyDescription={tr("__p0__ / __p1__ 尚未创建名单，可点击“新建名单”创建。", { p0: tenant.name, p1: region.name })}
          partial={Boolean((listsQuery.data as { partial?: boolean } | undefined)?.partial)}
          failedRegions={((
            listsQuery.data as { failedRegions?: string[] } | undefined
          )?.failedRegions) ?? []}
          onRetry={() => void listsQuery.refetch()}
        >
          <DataTable<ListRecord>
            caption={tr("名单列表")}
            columns={listColumns}
            rows={lists}
            rowKey={(record) => record.listId}
            page={page}
            pageSize={PAGE_SIZE}
            total={total}
            onPageChange={setPage}
          />
        </AsyncPage>
      </Card>

      {selectedList ? (
        <Card
          size="small"
          title={tr("名单详情与条目：__p0__", { p0: selectedList.name })}
          extra={
            <Space wrap>
              <Button size="small" disabled={!canWrite} onClick={openImport}>
                {tr("批量导入")}</Button>
              <Button
                size="small"
                disabled={!canRead}
                loading={exportMutation.isPending}
                onClick={() => exportMutation.mutate(selectedList.listId)}
              >
                {tr("导出 CSV（脱敏）")}</Button>
              <Button size="small" disabled={!canWrite} onClick={() => openUnblock()}>
                {tr("按条目/值解封")}</Button>
              <Button size="small" danger disabled={!canWrite} onClick={openRevoke}>
                {tr("批量撤销")}</Button>
              <Button
                size="small"
                disabled={!canWrite}
                loading={rotateMutation.isPending}
                onClick={() =>
                  confirmDanger(modal, {
                    title: tr("确认轮换名单 __p0__ 的 DEK？", { p0: selectedList.name }),
                    impact:
                      tr("将生成新 DEK 版本并按目标区域 KEK 分别封装；新条目使用新 DEK，历史条目仍可按旧版本读取。"),
                    auditAction: "list.dek.rotate",
                    okText: tr("确认轮换"),
                    onConfirm: async () => {
                      await rotateMutation.mutateAsync(selectedList.listId);
                    },
                  })
                }
              >
                {tr("轮换 DEK")}</Button>
            </Space>
          }
        >
          <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
            <Descriptions size="small" column={{ xs: 1, sm: 2, md: 3 }} bordered>
              <Descriptions.Item label={tr("名单 ID")}>
                <Typography.Text code>{selectedList.listId}</Typography.Text>
              </Descriptions.Item>
              <Descriptions.Item label={tr("匹配类型")}>
                {MATCH_TYPE_LABELS[selectedList.matchType] ?? selectedList.matchType}
              </Descriptions.Item>
              <Descriptions.Item label={tr("状态")}>
                <Tag color={LIST_STATE_COLORS[selectedList.state]}>
                  {LIST_STATE_LABELS[selectedList.state]}
                </Tag>
              </Descriptions.Item>
              <Descriptions.Item label={tr("目标区域")}>
                {selectedList.targetRegions.map((id) => regionName(id)).join("、") || "—"}
              </Descriptions.Item>
              <Descriptions.Item label={tr("来源")}>{selectedList.source}</Descriptions.Item>
              <Descriptions.Item label={tr("版本 / DEK")}>
                v{selectedList.version} / DEK v{selectedList.currentDekVersion}
              </Descriptions.Item>
              <Descriptions.Item label={tr("生效窗口 / 到期")} span={2}>
                {formatWindow(
                  selectedList.effectiveFrom,
                  selectedList.effectiveUntil,
                  selectedList.expireAt,
                )}
              </Descriptions.Item>
              <Descriptions.Item label={tr("描述")}>
                {selectedList.description || "—"}
              </Descriptions.Item>
            </Descriptions>

            {entriesQuery.isLoading ? (
              <PageLoading label={tr("正在加载脱敏条目…")} />
            ) : entriesQuery.error ? (
              <Alert
                type="error"
                showIcon
                title={tr("条目加载失败")}
                description={errorText(entriesQuery.error, tr("请稍后重试"))}
                action={
                  <Button size="small" onClick={() => void entriesQuery.refetch()}>
                    {tr("重试")}</Button>
                }
              />
            ) : (
              <DataTable<ListEntry>
                caption={tr("名单条目（脱敏与 HMAC 索引）")}
                columns={entryColumns}
                rows={entries}
                rowKey={(record) => record.entryId}
                page={entriesPage}
                pageSize={PAGE_SIZE}
                total={entriesTotal}
                onPageChange={setEntriesPage}
              />
            )}
          </Space>
        </Card>
      ) : null}

      <Modal
        title={tr("新建名单")}
        open={createOpen}
        onCancel={() => setCreateOpen(false)}
        onOk={submitCreate}
        okText={tr("创建名单")}
        cancelText={tr("取消")}
        confirmLoading={createMutation.isPending}
      >
        <Space orientation="vertical" size="small" style={{ width: "100%" }}>
          {createError ? (<ApiErrorNotice error={createError} title={tr("名单创建失败")} messageOverride={typeof createError === "string" ? createError : errorText(createError, tr("名单创建失败"))} compact />) : null}
          <Space orientation="vertical" size={2} style={{ width: "100%" }}>
            <span>{tr("名单名称")}</span>
            <Input
              aria-label={tr("名单名称")}
              value={createForm.name}
              onChange={(event) => setCreateForm({ ...createForm, name: event.target.value })}
              placeholder={tr("例如：未授权 USB 设备名单")}
              maxLength={128}
            />
          </Space>
          <Space orientation="vertical" size={2} style={{ width: "100%" }}>
            <span>{tr("匹配类型")}</span>
            <FilterSelect
              ariaLabel={tr("匹配类型")}
              placeholder={tr("精确匹配（EXACT）")}
              value={createForm.matchType === "EXACT" ? undefined : createForm.matchType}
              options={MATCH_TYPE_OPTIONS.filter((option) => option.value !== "EXACT")}
              onChange={(value) =>
                setCreateForm({
                  ...createForm,
                  matchType: (value as ListMatchType | undefined) ?? "EXACT",
                })
              }
              width={220}
            />
          </Space>
          <Space orientation="vertical" size={2} style={{ width: "100%" }}>
            <span>{tr("目标生效区域（跨域信封加密按目标区域 KEK 封装）")}</span>
            <Space wrap>
              {regions.map((item) => (
                <Checkbox
                  key={item.id}
                  checked={createForm.targetRegions.includes(item.id)}
                  onChange={(event) =>
                    setCreateForm({
                      ...createForm,
                      targetRegions: event.target.checked
                        ? [...createForm.targetRegions, item.id]
                        : createForm.targetRegions.filter((id) => id !== item.id),
                    })
                  }
                >
                  {item.name}
                </Checkbox>
              ))}
            </Space>
          </Space>
          <Space orientation="vertical" size={2} style={{ width: "100%" }}>
            <span>{tr("来源")}</span>
            <Input
              aria-label={tr("来源")}
              value={createForm.source}
              onChange={(event) => setCreateForm({ ...createForm, source: event.target.value })}
              placeholder="MANUAL"
              maxLength={64}
            />
          </Space>
          <Space orientation="vertical" size={2} style={{ width: "100%" }}>
            <span>{tr("描述")}</span>
            <Input
              aria-label={tr("描述")}
              value={createForm.description}
              onChange={(event) =>
                setCreateForm({ ...createForm, description: event.target.value })
              }
              placeholder={tr("可选，最多 500 字符")}
              maxLength={500}
            />
          </Space>
          <Space wrap size={8}>
            <Space orientation="vertical" size={2}>
              <span>{tr("生效开始时间（RFC3339，可选）")}</span>
              <Input
                aria-label={tr("名单生效开始时间")}
                value={createForm.effectiveFrom}
                onChange={(event) =>
                  setCreateForm({ ...createForm, effectiveFrom: event.target.value })
                }
                placeholder="2026-12-24T00:00:00Z"
                style={{ width: 210 }}
              />
            </Space>
            <Space orientation="vertical" size={2}>
              <span>{tr("生效结束时间（RFC3339，可选）")}</span>
              <Input
                aria-label={tr("名单生效结束时间")}
                value={createForm.effectiveUntil}
                onChange={(event) =>
                  setCreateForm({ ...createForm, effectiveUntil: event.target.value })
                }
                placeholder="2026-12-25T00:00:00Z"
                style={{ width: 210 }}
              />
            </Space>
            <Space orientation="vertical" size={2}>
              <span>{tr("到期时间（RFC3339，可选）")}</span>
              <Input
                aria-label={tr("名单到期时间")}
                value={createForm.expireAt}
                onChange={(event) => setCreateForm({ ...createForm, expireAt: event.target.value })}
                placeholder="2026-12-26T00:00:00Z"
                style={{ width: 210 }}
              />
            </Space>
          </Space>
        </Space>
      </Modal>

      <Modal
        title={tr("批量导入条目__p0__", { p0: selectedList ? `：${selectedList.name}` : "" })}
        open={importOpen}
        onCancel={() => setImportOpen(false)}
        onOk={submitImport}
        okText={tr("开始导入")}
        cancelText={tr("关闭")}
        confirmLoading={importMutation.isPending}
        width={760}
      >
        <Space orientation="vertical" size="small" style={{ width: "100%" }}>
          <Typography.Text type="secondary">
            {tr("CSV/TSV 首行需包含 value 列，可选 matchType/source/reason/expireAt/effectiveFrom/effectiveUntil； JSON 支持数组或 entries 包装对象；XLSX 的 content 需为工作簿 base64 编码（支持 data URL 前缀）。 逐行失败仅返回行号、字段与原因，不回显 L3 明文。")}</Typography.Text>
          <Space wrap size={12}>
            <Space orientation="vertical" size={2}>
              <span>{tr("导入格式")}</span>
              <FilterSelect
                ariaLabel={tr("导入格式")}
                placeholder="CSV"
                value={importFormat === "CSV" ? undefined : importFormat}
                options={FORMAT_OPTIONS.filter((option) => option.value !== "CSV")}
                onChange={(value) => setImportFormat((value as ListFormat | undefined) ?? "CSV")}
                width={200}
              />
            </Space>
            <Space orientation="vertical" size={2}>
              <span>{tr("写入模式")}</span>
              <FilterSelect
                ariaLabel={tr("写入模式")}
                placeholder={tr("仅创建（CREATE）")}
                value={importMode === "CREATE" ? undefined : importMode}
                options={MODE_OPTIONS.filter((option) => option.value !== "CREATE")}
                onChange={(value) =>
                  setImportMode((value as ListImportMode | undefined) ?? "CREATE")
                }
                width={200}
              />
            </Space>
          </Space>
          <Input.TextArea
            aria-label={tr("导入内容")}
            value={importContent}
            onChange={(event) => setImportContent(event.target.value)}
            autoSize={{ minRows: 8, maxRows: 16 }}
            spellCheck={false}
          />
          {importError ? (<ApiErrorNotice error={importError} title={tr("导入失败")} messageOverride={typeof importError === "string" ? importError : errorText(importError, tr("导入失败"))} compact />) : null}
          {importReport ? (
            <Space orientation="vertical" size="small" style={{ width: "100%" }}>
              <Alert
                type={importReport.failed > 0 ? "warning" : "success"}
                showIcon
                title={tr("导入回执 __p0__", { p0: importReport.reportId })}
                description={tr("格式 __p0__ / 模式 __p1__ / 名单版本 v__p2__：总计 __p3__，创建 __p4__，更新 __p5__，跳过 __p6__，失败 __p7__。", { p0: importReport.format, p1: importReport.mode, p2: importReport.listVersion, p3: importReport.total, p4: importReport.created, p5: importReport.updated, p6: importReport.skipped, p7: importReport.failed })}
              />
              {importReport.errors.length > 0 ? (
                <DataTable<ListImportReport["errors"][number]>
                  caption={tr("导入错误回执")}
                  columns={reportErrorColumns}
                  rows={importReport.errors}
                  rowKey={(record) => `${record.row}-${record.field}-${record.reason}`}
                  page={1}
                  pageSize={Math.max(importReport.errors.length, 10)}
                  total={importReport.errors.length}
                  onPageChange={() => undefined}
                />
              ) : null}
            </Space>
          ) : null}
        </Space>
      </Modal>

      <Modal
        title={tr("批量撤销名单条目__p0__", { p0: selectedList ? `：${selectedList.name}` : "" })}
        open={revokeOpen}
        onCancel={() => setRevokeOpen(false)}
        onOk={submitRevoke}
        okText={tr("确认撤销")}
        okButtonProps={{ danger: true }}
        cancelText={tr("取消")}
        confirmLoading={revokeMutation.isPending}
      >
        <Space orientation="vertical" size="small" style={{ width: "100%" }}>
          {revokeError ? (<ApiErrorNotice error={revokeError} title={tr("批量撤销失败")} messageOverride={typeof revokeError === "string" ? revokeError : errorText(revokeError, tr("批量撤销失败"))} compact />) : null}
          <Typography.Text type="secondary">
            {tr("应急批量撤销将把目标区域 ACTIVE 条目副本置为 DISABLED，推进名单版本使缓存失效并写入审计；不回显或记录条目明文。")}</Typography.Text>
          <AuditHint action="list.entries.revoke" />
          <Checkbox
            checked={revokeAll}
            onChange={(event) => setRevokeAll(event.target.checked)}
          >
            {tr("撤销该名单全部 ACTIVE 条目（ALL）")}</Checkbox>
          {!revokeAll ? (
            <Space orientation="vertical" size={2} style={{ width: "100%" }}>
              <span>{tr("条目 ID 列表（entryIds，每行或逗号分隔，最多 10000 条）")}</span>
              <Input.TextArea
                aria-label={tr("批量撤销条目 ID")}
                rows={4}
                value={revokeEntryIds}
                onChange={(event) => setRevokeEntryIds(event.target.value)}
                placeholder={"ent-xxxx\nent-yyyy"}
              />
            </Space>
          ) : null}
          <Space orientation="vertical" size={2} style={{ width: "100%" }}>
            <span>{tr("撤销原因")}</span>
            <Input
              aria-label={tr("批量撤销原因")}
              value={revokeReason}
              onChange={(event) => setRevokeReason(event.target.value)}
              placeholder={tr("例如：应急事件批量撤销阻断名单")}
              maxLength={500}
            />
          </Space>
        </Space>
      </Modal>

      <Modal
        title={tr("解封名单条目__p0__", { p0: selectedList ? `：${selectedList.name}` : "" })}
        open={unblockOpen}
        onCancel={() => setUnblockOpen(false)}
        onOk={submitUnblock}
        okText={tr("确认解封")}
        cancelText={tr("取消")}
        confirmLoading={unblockMutation.isPending}
      >
        <Space orientation="vertical" size="small" style={{ width: "100%" }}>
          {unblockError ? (<ApiErrorNotice error={unblockError} title={tr("解封失败")} messageOverride={typeof unblockError === "string" ? unblockError : errorText(unblockError, tr("解封失败"))} compact />) : null}
          <Typography.Text type="secondary">
            {tr("entryId 与 value 至少填写一个；解封仅作用于当前租户/区域与名单目标区域副本，原因会写入审计。")}</Typography.Text>
          <Space orientation="vertical" size={2} style={{ width: "100%" }}>
            <span>{tr("条目 ID（entryId）")}</span>
            <Input
              aria-label={tr("解封条目 ID")}
              value={unblockEntryId}
              onChange={(event) => setUnblockEntryId(event.target.value)}
              placeholder={tr("从条目列表选择或留空按值解封")}
            />
          </Space>
          <Space orientation="vertical" size={2} style={{ width: "100%" }}>
            <span>{tr("条目值（value，按值定位时填写）")}</span>
            <Input
              aria-label={tr("解封条目值")}
              value={unblockValue}
              onChange={(event) => setUnblockValue(event.target.value)}
              placeholder={tr("仅在服务端定位条目时使用，不写入审计")}
              maxLength={1024}
            />
          </Space>
          <Space orientation="vertical" size={2} style={{ width: "100%" }}>
            <span>{tr("解封原因")}</span>
            <Input
              aria-label={tr("解封原因")}
              value={unblockReason}
              onChange={(event) => setUnblockReason(event.target.value)}
              placeholder={tr("例如：误报复核确认解封")}
              maxLength={500}
            />
          </Space>
        </Space>
      </Modal>
    </Space>
  );
}
