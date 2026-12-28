import { tr } from "../../shared/portal/text";
import { useMutation, useQuery } from "@tanstack/react-query";
import { Alert, Button, Card, Descriptions, Input, Space, Tag, Typography, theme } from "antd";
import { useEffect, useState, type CSSProperties, type ReactNode } from "react";
import { useSearchParams } from "react-router-dom";
import {
  deleteExpiredAuditArchives,
  exportAuditRecords,
  getRegionAuditAnchors,
  listAuditArchives,
  listAuditDeletionProofs,
  listAuditEvents,
  runAuditArchive,
  verifyAuditArchives,
  verifyAuditChain,
  type AuditArchiveDeleteResult,
  type AuditArchiveItem,
  type AuditArchiveVerifyResult,
  type AuditDeletionProofRecord,
  type AuditEvent,
  type AuditExportResult,
  type RegionAuditAnchorStatus,
} from "../../shared/api/bffClient";
import { AsyncPage } from "../../shared/components/AsyncStates";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { useDebouncedValue } from "../../shared/hooks/useDebouncedValue";
import { FilterSelect } from "../../shared/components/FilterSelect";
import { PageHeader } from "../../shared/components/PageHeader";
import { formatDateTime, truncateHash } from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const PAGE_SIZE = 10;

const AUDIT_ACTION_OPTIONS = [
  { value: "rule.release.publish", label: "rule.release.publish" },
  { value: "rule.release.approve", label: "rule.release.approve" },
  { value: "rule.release.ack", label: "rule.release.ack" },
  { value: "rule.release.rollback", label: "rule.release.rollback" },
  { value: "device.sensitive.reveal", label: "device.sensitive.reveal" },
  { value: "enforcement.execute", label: "enforcement.execute" },
  { value: "action.approve", label: "action.approve" },
  { value: "alert.ack", label: "alert.ack" },
  { value: "alert.escalate", label: "alert.escalate" },
  { value: "alert.resolve", label: "alert.resolve" },
  { value: "alert.close", label: "alert.close" },
  { value: "command.completed", label: "command.completed" },
  { value: "audit.query", label: "audit.query" },
  { value: "audit.verify", label: "audit.verify" },
] as const;

const DECISION_COLORS: Record<string, string> = {
  ALLOW: "success",
  PUBLISH: "blue",
  APPROVE: "blue",
  ACK: "cyan",
  ROLLBACK: "blue",
  PENDING_APPROVAL: "blue",
  OUT_OF_SYNC: "blue",
  DENY: "red",
  FAIL: "red",
};

interface ReadonlyColumn<T> {
  key: string;
  title: string;
  render: (record: T) => ReactNode;
}

function ReadonlyTable<T>({
  caption,
  columns,
  rows,
  rowKey,
  emptyText,
}: {
  caption: string;
  columns: readonly ReadonlyColumn<T>[];
  rows: readonly T[];
  rowKey: (record: T) => string;
  emptyText: string;
}) {
  const { token } = theme.useToken();
  if (rows.length === 0) {
    return <Typography.Text type="secondary">{emptyText}</Typography.Text>;
  }
  return (
    <div
      role="region"
      aria-label={tr("__p0__，可横向滚动", { p0: caption })}
      tabIndex={0}
      style={{
        overflowX: "auto",
        border: `1px solid ${token.colorBorderSecondary}`,
        borderRadius: token.borderRadius,
      }}
    >
      <table style={{ width: "100%", borderCollapse: "collapse", fontSize: token.fontSize }}>
        <caption className="sr-only">{caption}</caption>
        <thead>
          <tr style={{ background: token.colorFillAlter, textAlign: "left" }}>
            {columns.map((column) => (
              <th
                key={column.key}
                scope="col"
                style={{
                  padding: "10px 12px",
                  fontWeight: 600,
                  whiteSpace: "nowrap",
                  borderBottom: `1px solid ${token.colorBorderSecondary}`,
                }}
              >
                {column.title}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((record) => (
            <tr key={rowKey(record)}>
              {columns.map((column) => (
                <td
                  key={column.key}
                  style={{
                    padding: "10px 12px",
                    borderBottom: `1px solid ${token.colorBorderSecondary}`,
                    verticalAlign: "top",
                  }}
                >
                  {column.render(record)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export default function AuditQueryPage() {
  const { tenant, region, role, can } = usePortal();
  const { token } = theme.useToken();
  const [searchParams, setSearchParams] = useSearchParams();

  const from = searchParams.get("from") ?? undefined;
  const to = searchParams.get("to") ?? undefined;
  const actor = searchParams.get("actor") ?? undefined;
  const action = searchParams.get("action") ?? undefined;
  const resource = searchParams.get("resource") ?? undefined;
  const decision = searchParams.get("decision") ?? undefined;
  const keyword = searchParams.get("keyword") ?? undefined;
  const traceId = searchParams.get("traceId") ?? undefined;
  const deviceIdHash = searchParams.get("deviceIdHash") ?? undefined;
  const page = Number(searchParams.get("page") ?? "1") || 1;
  const canRead = can("audit:read");
  const canArchive = can("audit:archive");
  const canDelete = can("audit:archive:delete");
  const canExport = can("audit:export");
  const scope = { tenantId: tenant.id, regionId: region.id, role: role.id };
  const scopeKey = `${tenant.id}:${region.id}:${role.id}`;

  const [archiveNotice, setArchiveNotice] = useState<string | null>(null);
  const [archiveError, setArchiveError] = useState<string | null>(null);
  const [deleteApprovalId, setDeleteApprovalId] = useState("");
  const [deletePurpose, setDeletePurpose] = useState("");
  const [deleteResult, setDeleteResult] = useState<{
    scope: string;
    data: AuditArchiveDeleteResult;
  } | null>(null);
  const [exportApprovalId, setExportApprovalId] = useState("");
  const [exportPurpose, setExportPurpose] = useState("");
  const [exportResult, setExportResult] = useState<{
    scope: string;
    data: AuditExportResult;
  } | null>(null);
  const activeDeleteResult = deleteResult?.scope === scopeKey ? deleteResult.data : null;
  const activeExportResult = exportResult?.scope === scopeKey ? exportResult.data : null;

  const updateParam = (key: string, value: string | undefined) => {
    setSearchParams(
      (previous) => {
        const next = new URLSearchParams(previous);
        if (value) {
          next.set(key, value);
        } else {
          next.delete(key);
        }
        if (key !== "page") {
          next.delete("page");
        }
        return next;
      },
      { replace: true },
    );
  };

  const resetFilters = () => {
    setSearchParams(new URLSearchParams(), { replace: true });
  };

  const [keywordInput, setKeywordInput] = useState(keyword ?? "");
  const debouncedKeyword = useDebouncedValue(keywordInput, 300);
  useEffect(() => {
    const normalized = debouncedKeyword.trim();
    if (normalized !== (keyword ?? "")) {
      updateParam("keyword", normalized || undefined);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [debouncedKeyword]);

  const query = useQuery({
    queryKey: [
      "audit-events",
      tenant.id,
      region.id,
      role.id,
      from,
      to,
      actor,
      action,
      resource,
      decision,
      keyword,
      traceId,
      deviceIdHash,
      page,
    ],
    queryFn: () =>
      listAuditEvents({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        from,
        to,
        actor,
        action,
        resource,
        decision,
        keyword,
        traceId,
        deviceIdHash,
        page,
        pageSize: PAGE_SIZE,
      }),
    enabled: canRead,
  });

  const chainQuery = useQuery({
    queryKey: ["audit-chain", tenant.id, region.id, role.id],
    queryFn: () =>
      verifyAuditChain({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
      }),
    enabled: canRead,
  });

  const archivesQuery = useQuery({
    queryKey: ["audit-archives", tenant.id, region.id, role.id],
    queryFn: () => listAuditArchives(scope),
    enabled: canRead,
  });

  const archiveVerifyQuery = useQuery({
    queryKey: ["audit-archives-verify", tenant.id, region.id, role.id],
    queryFn: () => verifyAuditArchives(scope),
    enabled: canRead,
  });

  const deletionProofsQuery = useQuery({
    queryKey: ["audit-deletion-proofs", tenant.id, region.id, role.id],
    queryFn: () => listAuditDeletionProofs(scope),
    enabled: canRead,
  });

  const regionAnchorsQuery = useQuery({
    queryKey: ["audit-region-anchors", tenant.id, region.id, role.id],
    queryFn: () => getRegionAuditAnchors(scope),
    enabled: canRead,
  });

  const refreshArchiveData = () => {
    void archivesQuery.refetch();
    void archiveVerifyQuery.refetch();
    void deletionProofsQuery.refetch();
    void regionAnchorsQuery.refetch();
  };

  const archiveRunMutation = useMutation({
    mutationFn: () => runAuditArchive(scope),
    onSuccess: (outcome) => {
      setArchiveError(null);
      setArchiveNotice(
        tr("归档任务已执行：新增归档 __p0__ 个，待重试 __p1__，丢弃 __p2____p3__。", { p0: outcome.data.archived.length, p1: outcome.data.pending, p2: outcome.data.dropped, p3: outcome.replayed ? tr("（幂等重放）") : "" }),
      );
      refreshArchiveData();
      void query.refetch();
      void chainQuery.refetch();
    },
    onError: (error) => {
      setArchiveNotice(null);
      setArchiveError(error instanceof Error ? error.message : tr("归档任务执行失败"));
    },
  });

  const archiveDeleteMutation = useMutation({
    mutationFn: () =>
      deleteExpiredAuditArchives({
        ...scope,
        approvalId: deleteApprovalId,
        purpose: deletePurpose,
      }),
    onSuccess: (outcome) => {
      setArchiveError(null);
      setDeleteResult({ scope: scopeKey, data: outcome.data });
      setArchiveNotice(
        outcome.data.executed
          ? tr("到期删除已执行：删除归档 __p0__ 个，删除证明 __p1____p2__。", { p0: outcome.data.deletedArchives.length, p1: outcome.data.proofObjectKey ?? "—", p2: outcome.replayed ? tr("（幂等重放）") : "" })
          : tr("到期删除已执行：当前没有到期的归档或热数据，未生成删除证明。"),
      );
      refreshArchiveData();
      void query.refetch();
      void chainQuery.refetch();
    },
    onError: (error) => {
      setArchiveNotice(null);
      setArchiveError(error instanceof Error ? error.message : tr("到期删除执行失败"));
    },
  });

  const auditExportMutation = useMutation({
    mutationFn: () =>
      exportAuditRecords({
        ...scope,
        approvalId: exportApprovalId,
        purpose: exportPurpose,
        from,
        to,
        actor,
        action,
        resource,
        decision,
        keyword,
      }),
    onSuccess: (outcome) => {
      setArchiveError(null);
      setExportResult({ scope: scopeKey, data: outcome.data });
      setArchiveNotice(
        tr("审计已导出：exportId __p0__，记录数 __p1__，审批编号 __p2____p3__。", { p0: outcome.data.exportId, p1: outcome.data.records.length, p2: outcome.data.approvalId, p3: outcome.replayed ? tr("（幂等重放）") : "" }),
      );
      void query.refetch();
      void chainQuery.refetch();
    },
    onError: (error) => {
      setArchiveNotice(null);
      setArchiveError(error instanceof Error ? error.message : tr("审计导出失败"));
    },
  });

  const inputStyle: CSSProperties = {
    height: 32,
    width: 150,
    padding: "0 8px",
    color: token.colorText,
    background: token.colorBgContainer,
    border: `1px solid ${token.colorBorder}`,
    borderRadius: token.borderRadius,
  };

  const filterField = (label: string, control: ReactNode) => (
    <Space orientation="vertical" size={2}>
      <Typography.Text type="secondary">{label}</Typography.Text>
      {control}
    </Space>
  );

  const columns: DataTableColumn<AuditEvent>[] = [
    {
      key: "eventId",
      title: tr("事件 ID"),
      width: 220,
      render: (record) => (
        <Typography.Text code title={record.eventId}>
          {truncateHash(record.eventId)}
        </Typography.Text>
      ),
    },
    {
      key: "occurredAt",
      title: tr("发生时间"),
      width: 180,
      render: (record) => formatDateTime(record.occurredAt),
    },
    {
      key: "actor",
      title: tr("用户"),
      width: 110,
      render: (record) => record.actor,
    },
    {
      key: "action",
      title: tr("动作"),
      width: 210,
      render: (record) => <Typography.Text code>{record.action}</Typography.Text>,
    },
    {
      key: "resource",
      title: tr("资源"),
      width: 220,
      render: (record) => <Typography.Text title={record.resource}>{record.resource}</Typography.Text>,
    },
    {
      key: "decision",
      title: tr("决策"),
      width: 150,
      render: (record) => (
        <Tag color={DECISION_COLORS[record.decision] ?? "default"}>{record.decision}</Tag>
      ),
    },
    {
      key: "chainSequence",
      title: tr("链序号"),
      width: 80,
      render: (record) => record.chainSequence,
    },
    {
      key: "hash",
      title: tr("记录哈希"),
      width: 130,
      render: (record) => (
        <Typography.Text code title={record.hash}>
          {record.hash ? truncateHash(record.hash) : "—"}
        </Typography.Text>
      ),
    },
    {
      key: "detail",
      title: tr("摘要"),
      width: 220,
      render: (record) => record.detail,
    },
  ];

  const hasFilter = Boolean(
    from || to || actor || action || resource || decision || keyword || traceId || deviceIdHash,
  );
  const chain = chainQuery.data;
  const archiveVerify: AuditArchiveVerifyResult | undefined = archiveVerifyQuery.data;
  const archives = archivesQuery.data?.items ?? [];
  const deletionProofs = deletionProofsQuery.data?.items ?? [];
  const regionAnchors: RegionAuditAnchorStatus | undefined = regionAnchorsQuery.data;

  const archiveColumns: readonly ReadonlyColumn<AuditArchiveItem>[] = [
    {
      key: "archiveId",
      title: tr("归档 ID"),
      render: (record) => (
        <Typography.Text code title={record.archiveId}>
          {truncateHash(record.archiveId)}
        </Typography.Text>
      ),
    },
    { key: "archiveDate", title: tr("归档日期"), render: (record) => record.archiveDate },
    { key: "seq", title: tr("序号范围"), render: (record) => `${record.fromSeq} - ${record.toSeq}` },
    { key: "recordCount", title: tr("记录数"), render: (record) => record.recordCount },
    {
      key: "objectKey",
      title: tr("对象键"),
      render: (record) => (
        <Typography.Text title={record.objectKey}>{record.objectKey}</Typography.Text>
      ),
    },
    {
      key: "checksum",
      title: tr("对象校验和"),
      render: (record) => (
        <Typography.Text code title={record.objectChecksum}>
          {truncateHash(record.objectChecksum)}
        </Typography.Text>
      ),
    },
    { key: "retention", title: tr("保留期"), render: (record) => tr("__p0__ 年", { p0: record.retentionYears }) },
    { key: "deleteAfter", title: tr("可删除时间"), render: (record) => formatDateTime(record.deleteAfter) },
    {
      key: "status",
      title: tr("状态"),
      render: (record) =>
        record.deletedAt ? (
          <Tag color="red" title={record.deletionProofId ?? undefined}>
            {tr("已删除 · ")}{record.deletionProofId ?? "—"}
          </Tag>
        ) : (
          <Tag color="success">{tr("有效")}</Tag>
        ),
    },
  ];

  const deletionProofColumns: readonly ReadonlyColumn<AuditDeletionProofRecord>[] = [
    {
      key: "proofId",
      title: tr("删除证明 ID"),
      render: (record) => (
        <Typography.Text code title={record.proofId}>
          {truncateHash(record.proofId)}
        </Typography.Text>
      ),
    },
    { key: "approvalId", title: tr("审批编号"), render: (record) => record.approvalId },
    { key: "purpose", title: tr("用途"), render: (record) => record.purpose },
    { key: "actor", title: tr("执行人"), render: (record) => record.actor },
    { key: "executedAt", title: tr("执行时间"), render: (record) => formatDateTime(record.executedAt) },
    {
      key: "deletedArchives",
      title: tr("删除归档"),
      render: (record) => tr("__p0__ 个", { p0: record.deletedArchives.length }),
    },
    {
      key: "hotPurge",
      title: tr("热数据清理"),
      render: (record) =>
        tr("__p0__ - __p1__（__p2__ 条，检查点 __p3__）", { p0: record.hotPurge.fromSeq, p1: record.hotPurge.toSeq, p2: record.hotPurge.deletedCount, p3: record.hotPurge.checkpointSeq }),
    },
    {
      key: "objectKey",
      title: tr("证明对象"),
      render: (record) => (
        <Typography.Text title={record.objectKey}>{record.objectKey}</Typography.Text>
      ),
    },
    {
      key: "objectChecksum",
      title: tr("证明校验和"),
      render: (record) => (
        <Typography.Text code title={record.objectChecksum}>
          {truncateHash(record.objectChecksum)}
        </Typography.Text>
      ),
    },
  ];

  const regionAnchorColumns: readonly ReadonlyColumn<
    RegionAuditAnchorStatus["anchors"][number]
  >[] = [
    { key: "anchorDate", title: tr("锚点日期"), render: (record) => record.anchorDate },
    { key: "chainLength", title: tr("链长度"), render: (record) => record.chainLength },
    {
      key: "rootHash",
      title: tr("根哈希"),
      render: (record) => (
        <Typography.Text code title={record.rootHash}>
          {truncateHash(record.rootHash)}
        </Typography.Text>
      ),
    },
    { key: "anchoredAt", title: tr("锚定时间"), render: (record) => formatDateTime(record.anchoredAt) },
  ];

  const exportRecordColumns: readonly ReadonlyColumn<AuditExportResult["records"][number]>[] = [
    {
      key: "seqNo",
      title: tr("链序号"),
      render: (record) => record.seqNo,
    },
    { key: "action", title: tr("动作"), render: (record) => <Typography.Text code>{record.action}</Typography.Text> },
    { key: "actor", title: tr("用户"), render: (record) => record.actor ?? "—" },
    { key: "resource", title: tr("资源"), render: (record) => record.resource ?? "—" },
    {
      key: "decision",
      title: tr("决策"),
      render: (record) => (
        <Tag color={DECISION_COLORS[record.decision ?? ""] ?? "default"}>{record.decision ?? "—"}</Tag>
      ),
    },
    { key: "at", title: tr("发生时间"), render: (record) => formatDateTime(record.at) },
    {
      key: "hash",
      title: tr("记录哈希"),
      render: (record) => (
        <Typography.Text code title={record.hash}>
          {truncateHash(record.hash)}
        </Typography.Text>
      ),
    },
    {
      key: "watermark",
      title: tr("水印"),
      render: (record) => <Typography.Text title={record.watermark}>{truncateHash(record.watermark)}</Typography.Text>,
    },
  ];

  const chainSegmentStatus = (segment: { valid: boolean; recordCount: number; problems: string[] }) => {
    if (!segment.valid) {
      return <Tag color="red">{tr("异常")}</Tag>;
    }
    if (segment.recordCount === 0) {
      return <Tag>{tr("无记录")}</Tag>;
    }
    return <Tag color="success">{tr("正常")}</Tag>;
  };

  return (
    <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.audit"
        description={tr("审计记录按区域链域隔离，查询行为本身也会写入审计。当前区域：__p0__。", { p0: region.name })}
        extra={
          <Button
            onClick={() => {
              void query.refetch();
              void chainQuery.refetch();
            }}
            disabled={!canRead}
          >
            {tr("刷新")}</Button>
        }
      />

      <Card size="small" title={tr("筛选条件")}>
        <Space wrap size={12}>
          {filterField(
            tr("开始日期"),
            <input
              type="date"
              aria-label={tr("开始日期")}
              value={from ?? ""}
              style={inputStyle}
              onChange={(event) => updateParam("from", event.target.value || undefined)}
            />,
          )}
          {filterField(
            tr("结束日期"),
            <input
              type="date"
              aria-label={tr("结束日期")}
              value={to ?? ""}
              style={inputStyle}
              onChange={(event) => updateParam("to", event.target.value || undefined)}
            />,
          )}
          {filterField(
            tr("用户"),
            <Input
              aria-label={tr("按用户筛选")}
              placeholder={tr("用户")}
              allowClear
              style={{ width: 150 }}
              value={actor ?? ""}
              onChange={(event) => updateParam("actor", event.target.value || undefined)}
            />,
          )}
          {filterField(
            tr("动作"),
            <FilterSelect
              ariaLabel={tr("按动作筛选")}
              placeholder={tr("全部动作")}
              value={action}
              options={AUDIT_ACTION_OPTIONS}
              onChange={(value) => updateParam("action", value)}
              width={210}
            />,
          )}
          {filterField(
            tr("资源 / 命令 ID"),
            <Input
              aria-label={tr("按资源筛选")}
              placeholder={tr("资源或命令 ID")}
              allowClear
              style={{ width: 200 }}
              value={resource ?? ""}
              onChange={(event) => updateParam("resource", event.target.value || undefined)}
            />,
          )}
          {filterField(
            tr("决策 / 结果"),
            <Input
              aria-label={tr("按决策筛选")}
              placeholder={tr("如 FAIL / ALLOW / DENY")}
              allowClear
              style={{ width: 160 }}
              value={decision ?? ""}
              onChange={(event) => updateParam("decision", event.target.value || undefined)}
            />,
          )}
          {filterField(
            tr("模糊关键字"),
            <Input
              aria-label={tr("按模糊关键字筛选")}
              placeholder={tr("用户、动作、资源或摘要关键字")}
              allowClear
              style={{ width: 210 }}
              value={keywordInput}
              onChange={(event) => setKeywordInput(event.target.value)}
            />,
          )}
          {filterField(
            "Trace ID",
            <Input
              aria-label={tr("按 Trace ID 筛选")}
              placeholder="Trace ID"
              allowClear
              style={{ width: 190 }}
              value={traceId ?? ""}
              onChange={(event) => updateParam("traceId", event.target.value || undefined)}
            />,
          )}
          {filterField(
            tr("设备摘要"),
            <Input
              aria-label={tr("按设备摘要筛选")}
              placeholder={tr("设备 HMAC 摘要")}
              allowClear
              style={{ width: 210 }}
              value={deviceIdHash ?? ""}
              onChange={(event) => updateParam("deviceIdHash", event.target.value || undefined)}
            />,
          )}
          <Button onClick={resetFilters} style={{ alignSelf: "flex-end" }}>
            {tr("重置筛选")}</Button>
        </Space>
      </Card>

      {canRead ? (
        <Card size="small" title={tr("哈希链校验")}>
          {chainQuery.isLoading ? (
            <Typography.Text type="secondary">{tr("正在校验审计哈希链…")}</Typography.Text>
          ) : null}
          {chainQuery.error ? (
            <Alert
              type="warning"
              showIcon
              title={tr("链校验暂时不可用")}
              description={tr("请稍后刷新重试；若持续失败，按 runbook 检查审计服务与链域完整性。")}
            />
          ) : null}
          {chain && !chain.valid ? (
            <Alert
              type="error"
              showIcon
              title={tr("审计链校验未通过")}
              description={chain.failureReason ?? tr("链域存在断裂，请按 runbook 冻结相关审计写入。")}
              style={{ marginBottom: 12 }}
            />
          ) : null}
          {chain ? (
            <Descriptions
              size="small"
              column={{ xs: 1, sm: 2, md: 3 }}
              items={[
                {
                  key: "valid",
                  label: tr("校验结果"),
                  children: (
                    <Tag color={chain.valid ? "success" : "red"}>
                      {chain.valid ? tr("通过") : tr("异常")}
                    </Tag>
                  ),
                },
                {
                  key: "scope",
                  label: tr("链域"),
                  children: <Typography.Text code>{chain.chainScope}</Typography.Text>,
                },
                {
                  key: "range",
                  label: tr("序号范围"),
                  children:
                    chain.recordCount > 0
                      ? `${chain.fromSequence} - ${chain.toSequence}`
                      : "—",
                },
                { key: "count", label: tr("记录数"), children: chain.recordCount },
                {
                  key: "rootHash",
                  label: tr("链尾哈希"),
                  children: chain.rootHash ? (
                    <Typography.Text code title={chain.rootHash}>
                      {truncateHash(chain.rootHash)}
                    </Typography.Text>
                  ) : (
                    "—"
                  ),
                },
                {
                  key: "checkedAt",
                  label: tr("校验时间"),
                  children: formatDateTime(chain.checkedAt),
                },
                {
                  key: "controlPlaneChain",
                  label: tr("控制面链"),
                  children: (
                    <Space size={6}>
                      {chainSegmentStatus(chain.controlPlane)}
                      <Typography.Text type="secondary">
                        {chain.controlPlane.recordCount}{tr(" 条")}</Typography.Text>
                    </Space>
                  ),
                },
                {
                  key: "regionChain",
                  label: tr("区域审计链"),
                  children: (
                    <Space size={6}>
                      {chainSegmentStatus(chain.region)}
                      <Typography.Text type="secondary">
                        {chain.region.recordCount}{tr(" 条")}</Typography.Text>
                    </Space>
                  ),
                },
              ]}
            />
          ) : null}
        </Card>
      ) : null}

      {canRead ? (
        <Card
          size="small"
          title={tr("审计归档、删除证明与导出")}
          extra={
            <Space wrap>
              <Button
                size="small"
                onClick={() => {
                  refreshArchiveData();
                }}
              >
                {tr("刷新归档")}</Button>
              <Button
                size="small"
                onClick={() => {
                  void archiveVerifyQuery.refetch();
                }}
              >
                {tr("校验归档")}</Button>
              {canArchive ? (
                <Button
                  size="small"
                  type="primary"
                  loading={archiveRunMutation.isPending}
                  onClick={() => {
                    archiveRunMutation.mutate();
                  }}
                >
                  {tr("立即归档")}</Button>
              ) : null}
            </Space>
          }
        >
          {archiveNotice ? (
            <Alert
              type="success"
              showIcon
              title={archiveNotice}
              style={{ marginBottom: 12 }}
            />
          ) : null}
          {archiveError ? (
            <Alert
              type="error"
              showIcon
              title={tr("归档操作失败")}
              description={archiveError}
              style={{ marginBottom: 12 }}
            />
          ) : null}

          <Space orientation="vertical" size="small" style={{ width: "100%", marginBottom: 12 }}>
            {archiveVerify ? (
              <>
                <Space wrap>
                  <Tag color={archiveVerify.valid ? "success" : "red"}>
                    {archiveVerify.valid ? tr("归档校验通过") : tr("归档校验未通过")}
                  </Tag>
                  <Typography.Text type="secondary">
                    {tr("热链 ")}{archiveVerify.chain.length}{tr(" 条 · 归档 ")}{archiveVerify.archives.length}{tr(" 个 · 锚点 ")}{archiveVerify.anchors.length}{tr(" 个 · 删除证明 ")}{archiveVerify.deletionProofs.length}{" "}
                    {tr("个 · 校验时间 ")}{formatDateTime(archiveVerify.checkedAt)}
                  </Typography.Text>
                </Space>
                {archiveVerify.problems.length > 0 ? (
                  <Typography.Text type="danger">
                    {archiveVerify.problems.join("；")}
                  </Typography.Text>
                ) : null}
              </>
            ) : archiveVerifyQuery.error ? (
              <Typography.Text type="secondary">
                {tr("归档校验暂时不可用，请稍后刷新重试。")}</Typography.Text>
            ) : (
              <Typography.Text type="secondary">{tr("正在加载归档校验结果…")}</Typography.Text>
            )}
          </Space>

          <Space orientation="vertical" size="small" style={{ width: "100%", marginBottom: 12 }}>
            <Space wrap>
              <Typography.Text strong>{tr("区域根哈希锚点")}</Typography.Text>
              {regionAnchors ? (
                <>
                  <Tag color={regionAnchors.valid ? "success" : "red"}>
                    {regionAnchors.valid ? tr("锚点连续") : tr("锚点异常")}
                  </Tag>
                  <Typography.Text type="secondary">
                    {tr("最新锚点日 ")}{regionAnchors.latestAnchorDate ?? "—"}{tr(" · 链长度")}{" "}
                    {regionAnchors.latestChainLength}{tr(" · 锚点数 ")}{regionAnchors.anchors.length}{tr(" · 校验时间 ")}{formatDateTime(regionAnchors.checkedAt)}
                  </Typography.Text>
                </>
              ) : regionAnchorsQuery.error ? (
                <Typography.Text type="secondary">
                  {tr("区域锚点暂时不可用，请稍后刷新重试。")}</Typography.Text>
              ) : (
                <Typography.Text type="secondary">{tr("正在加载区域锚点…")}</Typography.Text>
              )}
            </Space>
            {regionAnchors?.problems.length ? (
              <Typography.Text type="danger">{regionAnchors.problems.join("；")}</Typography.Text>
            ) : null}
            {regionAnchors && regionAnchors.anchors.length > 0 ? (
              <ReadonlyTable<RegionAuditAnchorStatus["anchors"][number]>
                caption={tr("区域根哈希锚点")}
                columns={regionAnchorColumns}
                rows={regionAnchors.anchors}
                rowKey={(record) => `${record.anchorDate}:${record.chainLength}`}
                emptyText={tr("暂无区域根哈希锚点")}
              />
            ) : null}
          </Space>

          <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
            {archivesQuery.isLoading ? (
              <Typography.Text type="secondary">{tr("正在加载归档清单…")}</Typography.Text>
            ) : archivesQuery.error ? (
              <Typography.Text type="secondary">{tr("归档清单暂时不可用，请稍后刷新重试。")}</Typography.Text>
            ) : (
              <ReadonlyTable<AuditArchiveItem>
                caption={tr("审计归档清单")}
                columns={archiveColumns}
                rows={archives}
                rowKey={(record) => record.archiveId}
                emptyText={tr("暂无审计归档")}
              />
            )}

            {deletionProofsQuery.error ? (
              <Typography.Text type="secondary">{tr("删除证明暂时不可用，请稍后刷新重试。")}</Typography.Text>
            ) : (
              <ReadonlyTable<AuditDeletionProofRecord>
                caption={tr("审计删除证明")}
                columns={deletionProofColumns}
                rows={deletionProofs}
                rowKey={(record) => record.proofId}
                emptyText={tr("暂无审计删除证明")}
              />
            )}
          </Space>

          {canDelete ? (
            <Card size="small" type="inner" title={tr("到期删除审批")} style={{ marginTop: 12 }}>
              <Space wrap size={12}>
                <Input
                  aria-label={tr("删除审批编号")}
                  placeholder={tr("审批编号（必填）")}
                  style={{ width: 220 }}
                  value={deleteApprovalId}
                  onChange={(event) => {
                    setDeleteApprovalId(event.target.value);
                  }}
                />
                <Input
                  aria-label={tr("删除用途")}
                  placeholder={tr("删除用途（必填）")}
                  style={{ width: 300 }}
                  value={deletePurpose}
                  onChange={(event) => {
                    setDeletePurpose(event.target.value);
                  }}
                />
                <Button
                  danger
                  type="primary"
                  loading={archiveDeleteMutation.isPending}
                  disabled={!deleteApprovalId.trim() || !deletePurpose.trim()}
                  onClick={() => {
                    archiveDeleteMutation.mutate();
                  }}
                >
                  {tr("执行到期删除")}</Button>
              </Space>
              <Typography.Text type="secondary" style={{ display: "block", marginTop: 8 }}>
                {tr("仅 ADMIN 可执行；删除到期归档与已归档过期热数据前缀，写入不可变删除证明并记入审计。")}</Typography.Text>
              {activeDeleteResult ? (
                <Descriptions
                  size="small"
                  column={{ xs: 1, sm: 2 }}
                  style={{ marginTop: 12 }}
                  items={[
                    {
                      key: "executed",
                      label: tr("执行结果"),
                      children: activeDeleteResult.executed ? tr("已执行删除") : tr("无到期内容"),
                    },
                    {
                      key: "archiveCount",
                      label: tr("删除归档数"),
                      children: activeDeleteResult.deletedArchives.length,
                    },
                    {
                      key: "proofObjectKey",
                      label: tr("删除证明对象"),
                      children: activeDeleteResult.proofObjectKey ?? "—",
                    },
                    {
                      key: "proofChecksum",
                      label: tr("证明校验和"),
                      children: activeDeleteResult.proofChecksum ? (
                        <Typography.Text code title={activeDeleteResult.proofChecksum}>
                          {truncateHash(activeDeleteResult.proofChecksum)}
                        </Typography.Text>
                      ) : (
                        "—"
                      ),
                    },
                  ]}
                />
              ) : null}
            </Card>
          ) : null}

          {canExport ? (
            <Card size="small" type="inner" title={tr("审计导出")} style={{ marginTop: 12 }}>
              <Space wrap size={12}>
                <Input
                  aria-label={tr("导出审批编号")}
                  placeholder={tr("审批编号（必填）")}
                  style={{ width: 220 }}
                  value={exportApprovalId}
                  onChange={(event) => {
                    setExportApprovalId(event.target.value);
                  }}
                />
                <Input
                  aria-label={tr("导出用途")}
                  placeholder={tr("导出用途（必填）")}
                  style={{ width: 300 }}
                  value={exportPurpose}
                  onChange={(event) => {
                    setExportPurpose(event.target.value);
                  }}
                />
                <Button
                  type="primary"
                  loading={auditExportMutation.isPending}
                  disabled={!exportApprovalId.trim() || !exportPurpose.trim()}
                  onClick={() => {
                    auditExportMutation.mutate();
                  }}
                >
                  {tr("导出审计")}</Button>
              </Space>
              <Typography.Text type="secondary" style={{ display: "block", marginTop: 8 }}>
                {tr("导出沿用当前筛选条件；必须填写审批编号与用途，结果带水印与 HMAC-SHA256 签名，导出行为写入审计链。")}</Typography.Text>
              {activeExportResult ? (
                <Space
                  orientation="vertical"
                  size="small"
                  style={{ width: "100%", marginTop: 12 }}
                >
                  <Descriptions
                    size="small"
                    column={{ xs: 1, sm: 2 }}
                    items={[
                      { key: "exportId", label: tr("导出 ID"), children: activeExportResult.exportId },
                      { key: "approvalId", label: tr("审批编号"), children: activeExportResult.approvalId },
                      { key: "purpose", label: tr("用途"), children: activeExportResult.purpose },
                      { key: "exportedBy", label: tr("导出人"), children: activeExportResult.exportedBy },
                      {
                        key: "exportedAt",
                        label: tr("导出时间"),
                        children: formatDateTime(activeExportResult.exportedAt),
                      },
                      {
                        key: "records",
                        label: tr("记录数"),
                        children: activeExportResult.records.length,
                      },
                      {
                        key: "watermark",
                        label: tr("水印"),
                        children: (
                          <Typography.Text code title={activeExportResult.watermark}>
                            {truncateHash(activeExportResult.watermark)}
                          </Typography.Text>
                        ),
                      },
                      {
                        key: "signature",
                        label: tr("签名"),
                        children: (
                          <Typography.Text
                            code
                            title={`${activeExportResult.signatureAlgorithm} ${activeExportResult.signature}`}
                          >
                            {activeExportResult.signatureAlgorithm} ·{" "}
                            {truncateHash(activeExportResult.signature)}
                          </Typography.Text>
                        ),
                      },
                    ]}
                  />
                  <Space wrap size={12}>
                    {activeExportResult.chainRoots.map((root) => (
                      <Typography.Text key={`${root.source}:${root.chainScope}`} type="secondary">
                        {root.source} · {root.chainScope} · {root.length}{tr(" 条 · 根哈希")}{" "}
                        <Typography.Text code title={root.rootHash}>
                          {truncateHash(root.rootHash)}
                        </Typography.Text>
                      </Typography.Text>
                    ))}
                  </Space>
                  <ReadonlyTable<AuditExportResult["records"][number]>
                    caption={tr("审计导出记录")}
                    columns={exportRecordColumns}
                    rows={activeExportResult.records.slice(0, 20)}
                    rowKey={(record) => `${record.chainScope}:${record.seqNo}`}
                    emptyText={tr("本次导出没有匹配的审计记录")}
                  />
                  {activeExportResult.records.length > 20 ? (
                    <Typography.Text type="secondary">
                      {tr("仅预览前 20 条，共 ")}{activeExportResult.records.length}{tr(" 条导出记录。")}</Typography.Text>
                  ) : null}
                </Space>
              ) : null}
            </Card>
          ) : null}
        </Card>
      ) : null}

      {query.data && chainQuery.error ? (
        <Alert
          type="warning"
          showIcon
          title={tr("部分审计模块加载失败")}
          description={tr("哈希链校验暂时不可用，已成功加载的审计事件列表继续保留。")}
          action={
            <Button size="small" onClick={() => void chainQuery.refetch()}>
              {tr("重试链校验")}</Button>
          }
        />
      ) : null}

      <AsyncPage
        loading={query.isLoading}
        error={query.error}
        forbidden={!canRead}
        forbiddenTitle={tr("无权限访问审计查询")}
        loadingLabel={tr("正在加载审计事件…")}
        empty={query.data ? query.data.items.length === 0 : false}
        emptyTitle={hasFilter ? tr("没有符合筛选条件的审计事件") : tr("当前数据范围暂无审计事件")}
        emptyDescription={
          hasFilter
            ? tr("请调整时间、用户、动作、资源、Trace ID 或设备摘要条件后重试。")
            : tr("__p0__ / __p1__ 尚未产生审计事件。", { p0: tenant.name, p1: region.name })
        }
        partial={query.data?.partial ?? false}
        failedRegions={query.data?.failedRegions ?? []}
        onRetry={() => void query.refetch()}
      >
        <DataTable<AuditEvent>
          caption={tr("审计事件列表")}
          columns={columns}
          rows={query.data?.items ?? []}
          rowKey={(record) => record.eventId}
          page={page}
          pageSize={PAGE_SIZE}
          total={query.data?.total ?? 0}
          onPageChange={(nextPage) => updateParam("page", String(nextPage))}
        />
      </AsyncPage>
    </Space>
  );
}
