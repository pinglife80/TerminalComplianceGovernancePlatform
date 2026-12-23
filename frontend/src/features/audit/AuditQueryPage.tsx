import { useQuery } from "@tanstack/react-query";
import { Alert, Button, Card, Descriptions, Input, Space, Tag, Typography, theme } from "antd";
import type { CSSProperties, ReactNode } from "react";
import { useSearchParams } from "react-router-dom";
import {
  listAuditEvents,
  verifyAuditChain,
  type AuditEvent,
} from "../../shared/api/bffClient";
import { AsyncPage } from "../../shared/components/AsyncStates";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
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
  ALLOW: "green",
  PUBLISH: "blue",
  APPROVE: "blue",
  ACK: "cyan",
  ROLLBACK: "blue",
  PENDING_APPROVAL: "blue",
  OUT_OF_SYNC: "blue",
  DENY: "red",
  FAIL: "red",
};

export default function AuditQueryPage() {
  const { tenant, region, role, can } = usePortal();
  const { token } = theme.useToken();
  const [searchParams, setSearchParams] = useSearchParams();

  const from = searchParams.get("from") ?? undefined;
  const to = searchParams.get("to") ?? undefined;
  const actor = searchParams.get("actor") ?? undefined;
  const action = searchParams.get("action") ?? undefined;
  const resource = searchParams.get("resource") ?? undefined;
  const traceId = searchParams.get("traceId") ?? undefined;
  const deviceIdHash = searchParams.get("deviceIdHash") ?? undefined;
  const page = Number(searchParams.get("page") ?? "1") || 1;
  const canRead = can("audit:read");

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
    <Space direction="vertical" size={2}>
      <Typography.Text type="secondary">{label}</Typography.Text>
      {control}
    </Space>
  );

  const columns: DataTableColumn<AuditEvent>[] = [
    {
      key: "eventId",
      title: "事件 ID",
      width: 220,
      render: (record) => (
        <Typography.Text code title={record.eventId}>
          {truncateHash(record.eventId)}
        </Typography.Text>
      ),
    },
    {
      key: "occurredAt",
      title: "发生时间",
      width: 180,
      render: (record) => formatDateTime(record.occurredAt),
    },
    {
      key: "actor",
      title: "用户",
      width: 110,
      render: (record) => record.actor,
    },
    {
      key: "action",
      title: "动作",
      width: 210,
      render: (record) => <Typography.Text code>{record.action}</Typography.Text>,
    },
    {
      key: "resource",
      title: "资源",
      width: 220,
      render: (record) => <Typography.Text title={record.resource}>{record.resource}</Typography.Text>,
    },
    {
      key: "decision",
      title: "决策",
      width: 150,
      render: (record) => (
        <Tag color={DECISION_COLORS[record.decision] ?? "default"}>{record.decision}</Tag>
      ),
    },
    {
      key: "chainSequence",
      title: "链序号",
      width: 80,
      render: (record) => record.chainSequence,
    },
    {
      key: "hash",
      title: "记录哈希",
      width: 130,
      render: (record) => (
        <Typography.Text code title={record.hash}>
          {record.hash ? truncateHash(record.hash) : "—"}
        </Typography.Text>
      ),
    },
    {
      key: "detail",
      title: "摘要",
      width: 220,
      render: (record) => record.detail,
    },
  ];

  const hasFilter = Boolean(from || to || actor || action || resource || traceId || deviceIdHash);
  const chain = chainQuery.data;
  const chainSegmentStatus = (segment: { valid: boolean; recordCount: number; problems: string[] }) => {
    if (!segment.valid) {
      return <Tag color="red">异常</Tag>;
    }
    if (segment.recordCount === 0) {
      return <Tag>无记录</Tag>;
    }
    return <Tag color="green">正常</Tag>;
  };

  return (
    <Space direction="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        title="审计查询"
        description={`审计记录按区域链域隔离，查询行为本身也会写入审计。当前区域：${region.name}。`}
        extra={
          <Button
            onClick={() => {
              void query.refetch();
              void chainQuery.refetch();
            }}
            disabled={!canRead}
          >
            刷新
          </Button>
        }
      />

      <Card size="small" title="筛选条件">
        <Space wrap size={12}>
          {filterField(
            "开始日期",
            <input
              type="date"
              aria-label="开始日期"
              value={from ?? ""}
              style={inputStyle}
              onChange={(event) => updateParam("from", event.target.value || undefined)}
            />,
          )}
          {filterField(
            "结束日期",
            <input
              type="date"
              aria-label="结束日期"
              value={to ?? ""}
              style={inputStyle}
              onChange={(event) => updateParam("to", event.target.value || undefined)}
            />,
          )}
          {filterField(
            "用户",
            <Input
              aria-label="按用户筛选"
              placeholder="用户"
              allowClear
              style={{ width: 150 }}
              value={actor ?? ""}
              onChange={(event) => updateParam("actor", event.target.value || undefined)}
            />,
          )}
          {filterField(
            "动作",
            <FilterSelect
              ariaLabel="按动作筛选"
              placeholder="全部动作"
              value={action}
              options={AUDIT_ACTION_OPTIONS}
              onChange={(value) => updateParam("action", value)}
              width={210}
            />,
          )}
          {filterField(
            "资源 / 命令 ID",
            <Input
              aria-label="按资源筛选"
              placeholder="资源或命令 ID"
              allowClear
              style={{ width: 200 }}
              value={resource ?? ""}
              onChange={(event) => updateParam("resource", event.target.value || undefined)}
            />,
          )}
          {filterField(
            "Trace ID",
            <Input
              aria-label="按 Trace ID 筛选"
              placeholder="Trace ID"
              allowClear
              style={{ width: 190 }}
              value={traceId ?? ""}
              onChange={(event) => updateParam("traceId", event.target.value || undefined)}
            />,
          )}
          {filterField(
            "设备摘要",
            <Input
              aria-label="按设备摘要筛选"
              placeholder="设备 HMAC 摘要"
              allowClear
              style={{ width: 210 }}
              value={deviceIdHash ?? ""}
              onChange={(event) => updateParam("deviceIdHash", event.target.value || undefined)}
            />,
          )}
          <Button onClick={resetFilters} style={{ alignSelf: "flex-end" }}>
            重置筛选
          </Button>
        </Space>
      </Card>

      {canRead ? (
        <Card size="small" title="哈希链校验">
          {chainQuery.isLoading ? (
            <Typography.Text type="secondary">正在校验审计哈希链…</Typography.Text>
          ) : null}
          {chainQuery.error ? (
            <Alert
              type="warning"
              showIcon
              message="链校验暂时不可用"
              description="请稍后刷新重试；若持续失败，按 runbook 检查审计服务与链域完整性。"
            />
          ) : null}
          {chain && !chain.valid ? (
            <Alert
              type="error"
              showIcon
              message="审计链校验未通过"
              description={chain.failureReason ?? "链域存在断裂，请按 runbook 冻结相关审计写入。"}
              style={{ marginBottom: 12 }}
            />
          ) : null}
          {chain ? (
            <Descriptions
              size="small"
              column={3}
              items={[
                {
                  key: "valid",
                  label: "校验结果",
                  children: (
                    <Tag color={chain.valid ? "green" : "red"}>
                      {chain.valid ? "通过" : "异常"}
                    </Tag>
                  ),
                },
                {
                  key: "scope",
                  label: "链域",
                  children: <Typography.Text code>{chain.chainScope}</Typography.Text>,
                },
                {
                  key: "range",
                  label: "序号范围",
                  children:
                    chain.recordCount > 0
                      ? `${chain.fromSequence} - ${chain.toSequence}`
                      : "—",
                },
                { key: "count", label: "记录数", children: chain.recordCount },
                {
                  key: "rootHash",
                  label: "链尾哈希",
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
                  label: "校验时间",
                  children: formatDateTime(chain.checkedAt),
                },
                {
                  key: "controlPlaneChain",
                  label: "控制面链",
                  children: (
                    <Space size={6}>
                      {chainSegmentStatus(chain.controlPlane)}
                      <Typography.Text type="secondary">
                        {chain.controlPlane.recordCount} 条
                      </Typography.Text>
                    </Space>
                  ),
                },
                {
                  key: "regionChain",
                  label: "区域审计链",
                  children: (
                    <Space size={6}>
                      {chainSegmentStatus(chain.region)}
                      <Typography.Text type="secondary">
                        {chain.region.recordCount} 条
                      </Typography.Text>
                    </Space>
                  ),
                },
              ]}
            />
          ) : null}
        </Card>
      ) : null}

      {query.data && chainQuery.error ? (
        <Alert
          type="warning"
          showIcon
          message="部分审计模块加载失败"
          description="哈希链校验暂时不可用，已成功加载的审计事件列表继续保留。"
          action={
            <Button size="small" onClick={() => void chainQuery.refetch()}>
              重试链校验
            </Button>
          }
        />
      ) : null}

      <AsyncPage
        loading={query.isLoading}
        error={query.error}
        forbidden={!canRead}
        forbiddenTitle="无权限访问审计查询"
        loadingLabel="正在加载审计事件…"
        empty={query.data ? query.data.items.length === 0 : false}
        emptyTitle={hasFilter ? "没有符合筛选条件的审计事件" : "当前数据范围暂无审计事件"}
        emptyDescription={
          hasFilter
            ? "请调整时间、用户、动作、资源、Trace ID 或设备摘要条件后重试。"
            : `${tenant.name} / ${region.name} 尚未产生审计事件。`
        }
        partial={query.data?.partial ?? false}
        failedRegions={query.data?.failedRegions ?? []}
        onRetry={() => void query.refetch()}
      >
        <DataTable<AuditEvent>
          caption="审计事件列表"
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
