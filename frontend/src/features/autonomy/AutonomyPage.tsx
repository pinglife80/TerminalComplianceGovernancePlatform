import { localized, tr } from "../../shared/portal/text";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { App, Alert, Button, Card, Descriptions, Space, Tag, Typography, message } from "antd";
import { useState } from "react";
import { Link } from "react-router-dom";
import {
  confirmAutonomyConflict,
  exportAutonomyDiff,
  getAutonomyStatus,
  reconcileAutonomy,
  type AutonomyConflictItem,
  type AutonomyDiff,
  type AutonomyReport,
  type AutonomyStatus,
} from "../../shared/api/bffClient";
import {
  PortalApiError,
  PortalForbiddenError,
  PortalTimeoutError,
  PortalUnavailableError,
  errorMessage,
} from "../../shared/api/errors";
import { AsyncPage, PageLoading } from "../../shared/components/AsyncStates";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { InfoNotice } from "../../shared/components/InfoNotice";
import { confirmDanger } from "../../shared/components/DangerConfirm";
import { PageHeader } from "../../shared/components/PageHeader";
import { formatDateTime, truncateHash } from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const STATE_LABELS: Record<string, string> = localized({
  ONLINE: "在线",
  OFFLINE: "中心不可达/离线",
  OUT_OF_SYNC: "存在版本差异",
});

const STATE_COLORS: Record<string, string> = {
  ONLINE: "success",
  OFFLINE: "red",
  OUT_OF_SYNC: "blue",
};

const DIFF_KIND_LABELS: Record<string, string> = localized({
  MISSING: "缺失",
  DIVERGED: "版本落后",
  CONFLICT: "冲突（需人工确认）",
});

const DIFF_KIND_COLORS: Record<string, string> = {
  MISSING: "red",
  DIVERGED: "blue",
  CONFLICT: "red",
};

function autonomyFailure(error: unknown): { title: string; description: string; auditLink?: string } {
  if (error instanceof PortalForbiddenError) {
    return {
      title: tr("越域或无权限（403）"),
      description: tr("__p0__。自治对账状态仅允许当前会话区域查询；触发对账与冲突确认需要 rule:write（ADMIN）。", { p0: error.message }),
      auditLink: "/audit?action=access",
    };
  }
  if (error instanceof PortalUnavailableError) {
    return {
      title: tr("自治对账服务暂不可用（503）"),
      description: tr("__p0__；请确认区域数据面已启用 AUTONOMY_ENABLED 且中心可达。", { p0: error.message }),
    };
  }
  if (error instanceof PortalTimeoutError) {
    return {
      title: tr("自治对账请求超时（504）"),
      description: tr("可稍后重试；对账失败计数与升级告警由区域自治对账器维护。"),
    };
  }
  if (error instanceof PortalApiError && error.status === 404) {
    return {
      title: tr("自治对账未启用（404）"),
      description: tr("区域数据面未启用 AUTONOMY_ENABLED 或未注册自治内部端点。"),
    };
  }
  return {
    title: tr("区域自治对账操作失败"),
    description: errorMessage(error, tr("请稍后重试。")),
  };
}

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
    // 测试/受限运行环境不支持 Blob 下载时忽略下载触发，导出结果提示仍保留。
  }
}

function formatDurationNs(value: unknown): string {
  if (typeof value !== "number" || value <= 0) {
    return "—";
  }
  const seconds = value / 1_000_000_000;
  if (seconds >= 3600) {
    return tr("__p0__ 小时", { p0: (seconds / 3600).toFixed(2) });
  }
  if (seconds >= 60) {
    return tr("__p0__ 分钟", { p0: (seconds / 60).toFixed(1) });
  }
  return tr("__p0__ 秒", { p0: seconds.toFixed(1) });
}

export default function AutonomyPage() {
  const { modal } = App.useApp();
  const { tenant, region, role, can } = usePortal();
  const queryClient = useQueryClient();
  const canRead = can("rule:read");
  const canWrite = can("rule:write");
  const [notice, setNotice] = useState<string | null>(null);
  const [lastConfirmed, setLastConfirmed] = useState<AutonomyConflictItem | null>(null);

  const context = { tenantId: tenant.id, regionId: region.id, role: role.id };

  const statusQuery = useQuery({
    queryKey: ["autonomy-status", tenant.id, region.id, role.id],
    queryFn: () => getAutonomyStatus(context),
    enabled: canRead,
  });

  const invalidateAll = () => {
    void queryClient.invalidateQueries({ queryKey: ["autonomy-status"] });
    void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
  };

  const reconcileMutation = useMutation({
    mutationFn: () => reconcileAutonomy(context),
    onSuccess: (outcome) => {
      const report: AutonomyReport = outcome.data;
      setNotice(
        tr("对账完成：状态 __p0__，期望版本 __p1__，实际版本 __p2__，差异 __p3__ 条，连续失败 __p4__ 次__p5__。", { p0: report.state, p1: report.desiredVersion, p2: report.actualVersion, p3: report.diffs.length, p4: report.consecutiveFailures, p5: report.alertRaised ? tr("（已触发升级告警）") : "" }),
      );
      message.success(tr("对账完成：__p0__", { p0: report.state }));
      invalidateAll();
    },
    onError: (error) => message.error(autonomyFailure(error).description),
  });

  const confirmMutation = useMutation({
    mutationFn: (ruleId: string) => confirmAutonomyConflict({ ...context, ruleId }),
    onSuccess: (outcome) => {
      setLastConfirmed(outcome.data);
      setNotice(
        tr("冲突项 __p0__ 已由 __p1__ 人工确认（幂等，不重复处置）；后续可出现新的冲突项。", { p0: outcome.data.diff.ruleId, p1: outcome.data.confirmedBy ?? role.name }),
      );
      message.success(tr("冲突已人工确认"));
      invalidateAll();
    },
    onError: (error) => message.error(autonomyFailure(error).description),
  });

  const diffExportMutation = useMutation({
    mutationFn: () => exportAutonomyDiff(context),
    onSuccess: (csv) => {
      const trimmed = csv.trim();
      const rows = trimmed ? Math.max(0, trimmed.split(/\r?\n/).length - 1) : 0;
      setNotice(tr("差异 CSV 已导出：__p0__ 条差异行__p1__，导出行为已写入审计。", { p0: rows, p1: rows === 0 ? tr("（仅表头）") : "" }));
      message.success(tr("差异 CSV 已导出（__p0__ 行）", { p0: rows }));
      invalidateAll();
      downloadCsv(`autonomy-diff-${region.id}.csv`, csv);
    },
    onError: (error) => message.error(autonomyFailure(error).description),
  });

  const status: AutonomyStatus | undefined = statusQuery.data;
  const report: AutonomyReport | undefined = status?.report;
  const pendingConflicts = status?.pendingConflicts ?? [];
  const diffs = report?.diffs ?? [];
  const failure = reconcileMutation.error
    ? autonomyFailure(reconcileMutation.error)
    : confirmMutation.error
      ? autonomyFailure(confirmMutation.error)
      : diffExportMutation.error
        ? autonomyFailure(diffExportMutation.error)
        : null;

  const diffColumns: DataTableColumn<AutonomyDiff>[] = [
    {
      key: "ruleId",
      title: tr("规则 ID"),
      width: 150,
      render: (record) => <Typography.Text code>{record.ruleId}</Typography.Text>,
    },
    {
      key: "kind",
      title: tr("差异类型"),
      width: 150,
      render: (record) => (
        <Tag color={DIFF_KIND_COLORS[record.kind] ?? "default"}>
          {DIFF_KIND_LABELS[record.kind] ?? record.kind}
        </Tag>
      ),
    },
    {
      key: "desired",
      title: tr("期望版本/校验和"),
      width: 190,
      render: (record) =>
        `${record.desiredVersion ?? "—"} / ${
          record.desiredChecksum ? truncateHash(record.desiredChecksum) : "—"
        }`,
    },
    {
      key: "actual",
      title: tr("实际版本/校验和"),
      width: 190,
      render: (record) =>
        `${record.actualVersion ?? "—"} / ${
          record.actualChecksum ? truncateHash(record.actualChecksum) : "—"
        }`,
    },
    {
      key: "manual",
      title: tr("需人工确认"),
      width: 110,
      render: (record) => (record.requiresManualConfirm ? tr("是") : tr("否")),
    },
  ];

  const conflictColumns: DataTableColumn<AutonomyConflictItem>[] = [
    {
      key: "ruleId",
      title: tr("规则 ID"),
      width: 150,
      render: (record) => <Typography.Text code>{record.diff.ruleId}</Typography.Text>,
    },
    {
      key: "kind",
      title: tr("冲突类型"),
      width: 140,
      render: (record) => (
        <Tag color={DIFF_KIND_COLORS[record.diff.kind] ?? "red"}>
          {DIFF_KIND_LABELS[record.diff.kind] ?? record.diff.kind}
        </Tag>
      ),
    },
    {
      key: "desired",
      title: tr("期望版本"),
      width: 110,
      render: (record) => record.diff.desiredVersion ?? "—",
    },
    {
      key: "actual",
      title: tr("实际版本"),
      width: 110,
      render: (record) => record.diff.actualVersion ?? "—",
    },
    {
      key: "status",
      title: tr("确认状态"),
      width: 110,
      render: (record) => (
        <Tag color={record.status === "CONFIRMED" ? "success" : "blue"}>{record.status}</Tag>
      ),
    },
    {
      key: "actions",
      title: tr("操作"),
      width: 130,
      render: (record) => (
        <Button
          size="small"
          type="primary"
          disabled={!canWrite || record.status === "CONFIRMED"}
          loading={confirmMutation.isPending}
          onClick={() =>
            confirmDanger(modal, {
              title: tr("确认冲突规则 __p0__？", { p0: record.diff.ruleId }),
              impact:
                tr("人工确认仅标记冲突并记录审计，不自动覆盖区域版本；重复确认幂等，不会重复处置。"),
              auditAction: "autonomy.conflict.confirm",
              okText: tr("确认冲突"),
              onConfirm: async () => {
                await confirmMutation.mutateAsync(record.diff.ruleId);
              },
            })
          }
        >
          {tr("人工确认")}</Button>
      ),
    },
  ];

  return (
    <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.autonomy"
        description={tr("区域期望/实际版本对账、离线缓存与事件缓冲、连续失败升级告警与冲突人工确认。当前区域：__p0__。", { p0: region.name })}
        extra={
          <Space wrap>
            <Button onClick={() => void statusQuery.refetch()} disabled={!canRead}>
              {tr("刷新")}</Button>
            <Button
              onClick={() => diffExportMutation.mutate()}
              disabled={!canRead}
              loading={diffExportMutation.isPending}
            >
              {tr("导出差异 CSV")}</Button>
            <Button
              type="primary"
              disabled={!canWrite}
              loading={reconcileMutation.isPending}
              onClick={() => reconcileMutation.mutate()}
            >
              {tr("立即对账")}</Button>
          </Space>
        }
      />

      <InfoNotice title={tr("自治对账审计与边界")}>
        <Space orientation="vertical" size={2}>
          <span>
            {tr("手动触发对账与冲突人工确认会写入控制面审计 autonomy.reconcile / autonomy.conflict.confirm， 并同步区域审计哈希链；中心不可达时区域继续使用最后已知缓存与本地缓冲事件。")}</span>
          <Link to="/audit?action=autonomy.reconcile">{tr("查看自治对账审计")}</Link>
        </Space>
      </InfoNotice>

      {!canWrite && canRead ? (
        <Alert
          type="warning"
          showIcon
          title={tr("当前角色只读")}
          description={tr("“立即对账”与冲突“人工确认”需要 rule:write 权限（对应 ADMIN 角色）。")}
        />
      ) : null}

      {notice ? (
        <Alert
          type="success"
          showIcon
          closable
          title={tr("最近一次自治对账操作")}
          description={notice}
          onClose={() => setNotice(null)}
        />
      ) : null}

      {failure ? (
        <Alert
          type="error"
          showIcon
          title={failure.title}
          description={
            <Space orientation="vertical" size={2}>
              <span>{failure.description}</span>
              {failure.auditLink ? <Link to={failure.auditLink}>{tr("查看访问拒绝审计")}</Link> : null}
            </Space>
          }
        />
      ) : null}

      <AsyncPage
        loading={statusQuery.isLoading}
        error={statusQuery.error}
        forbidden={!canRead}
        forbiddenTitle={tr("无权限访问区域自治对账")}
        loadingLabel={tr("正在加载区域自治对账状态…")}
        empty={!statusQuery.isLoading && !statusQuery.error && Boolean(status) && !report}
        emptyTitle={tr("暂无对账记录")}
        emptyDescription={tr("区域尚未执行过对账。")}
        partial={Boolean((statusQuery.data as { partial?: boolean } | undefined)?.partial)}
        failedRegions={((statusQuery.data as { failedRegions?: string[] } | undefined)?.failedRegions) ?? []}
        onRetry={() => void statusQuery.refetch()}
      >
        {status && report ? (
          <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
            {status.state === "OFFLINE" ? (
              <Alert
                type="error"
                showIcon
                title={tr("中心不可达：区域处于离线自治状态")}
                description={tr("区域继续使用最后已知缓存运行并按 5 分钟周期尝试对账；连续 3 次失败仅触发一次升级告警，恢复后按版本对账。")}
              />
            ) : status.state === "OUT_OF_SYNC" ? (
              <Alert
                type="warning"
                showIcon
                title={tr("存在版本差异，需要处理")}
                description={tr("可自动追平的缺失/落后差异按期望版本重推；冲突项必须人工确认。")}
              />
            ) : (
              <Alert type="success" showIcon title={tr("区域期望与实际版本一致")} />
            )}

            <Card size="small" title={tr("对账状态总览")}>
              <Descriptions size="small" column={{ xs: 1, sm: 2, md: 3 }} bordered>
                <Descriptions.Item label={tr("区域状态")}>
                  <Tag color={STATE_COLORS[status.state] ?? "default"}>
                    {STATE_LABELS[status.state] ?? status.state}
                  </Tag>
                </Descriptions.Item>
                <Descriptions.Item label={tr("缓存版本")}>v{status.cachedVersion}</Descriptions.Item>
                <Descriptions.Item label={tr("是否同步")}>
                  <Tag color={report.inSync ? "success" : "red"}>
                    {report.inSync ? tr("已同步") : tr("未同步")}
                  </Tag>
                </Descriptions.Item>
                <Descriptions.Item label={tr("期望版本")}>v{report.desiredVersion}</Descriptions.Item>
                <Descriptions.Item label={tr("实际版本")}>v{report.actualVersion}</Descriptions.Item>
                <Descriptions.Item label={tr("连续失败次数")}>
                  {report.consecutiveFailures}{tr("（阈值 3）")}</Descriptions.Item>
                <Descriptions.Item label={tr("离线起点")}>
                  {report.offlineSince ? formatDateTime(report.offlineSince) : "—"}
                </Descriptions.Item>
                <Descriptions.Item label={tr("离线时长")}>
                  {formatDurationNs(report.offlineDuration)}
                </Descriptions.Item>
                <Descriptions.Item label={tr("升级告警")}>
                  {report.alertRaised ? tr("已触发（RECONCILE_FAILED）") : tr("未触发")}
                </Descriptions.Item>
                <Descriptions.Item label={tr("最近对账时间")}>
                  {report.reconciledAt ? formatDateTime(report.reconciledAt) : "—"}
                </Descriptions.Item>
                <Descriptions.Item label={tr("离线事件缓冲")}>
                  {status.bufferedEvents}{tr(" 条（恢复后幂等补传）")}</Descriptions.Item>
                <Descriptions.Item label={tr("待确认冲突")}>
                  {pendingConflicts.length}{tr(" 条")}</Descriptions.Item>
              </Descriptions>
            </Card>

            <Card size="small" title={tr("版本差异（__p0__ 条）", { p0: diffs.length })}>
              {diffs.length === 0 ? (
                <Typography.Text type="secondary">{tr("当前期望与实际版本一致，无差异。")}</Typography.Text>
              ) : (
                <DataTable<AutonomyDiff>
                  caption={tr("区域自治对账差异")}
                  columns={diffColumns}
                  rows={diffs}
                  rowKey={(record) => `${record.ruleId}:${record.kind}`}
                  page={1}
                  pageSize={Math.max(diffs.length, 10)}
                  total={diffs.length}
                  onPageChange={() => undefined}
                />
              )}
            </Card>

            <Card size="small" title={tr("待人工确认冲突（__p0__ 条）", { p0: pendingConflicts.length })}>
              {lastConfirmed ? (
                <Alert
                  type="info"
                  showIcon
                  style={{ marginBottom: 12 }}
                  title={tr("最近确认：__p0__（__p1__，确认人 __p2__）", { p0: lastConfirmed.diff.ruleId, p1: lastConfirmed.status, p2: lastConfirmed.confirmedBy ?? "—" })}
                  description={
                    lastConfirmed.confirmedAt
                      ? tr("确认时间 __p0__；重复确认不会重复处置。", { p0: formatDateTime(lastConfirmed.confirmedAt) })
                      : undefined
                  }
                />
              ) : null}
              {pendingConflicts.length === 0 ? (
                <Typography.Text type="secondary">{tr("当前没有待人工确认的冲突项。")}</Typography.Text>
              ) : (
                <DataTable<AutonomyConflictItem>
                  caption={tr("区域自治待确认冲突")}
                  columns={conflictColumns}
                  rows={pendingConflicts}
                  rowKey={(record) => record.diff.ruleId}
                  page={1}
                  pageSize={Math.max(pendingConflicts.length, 10)}
                  total={pendingConflicts.length}
                  onPageChange={() => undefined}
                />
              )}
            </Card>
          </Space>
        ) : (
          <PageLoading label={tr("正在加载区域自治对账状态…")} />
        )}
      </AsyncPage>
    </Space>
  );
}
