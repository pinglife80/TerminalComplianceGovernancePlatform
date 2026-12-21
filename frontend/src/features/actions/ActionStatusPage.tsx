import { useQuery } from "@tanstack/react-query";
import { Button, Card, Space, Tag, Typography } from "antd";
import { useSearchParams } from "react-router-dom";
import {
  listActions,
  parsePageState,
  type Action,
  type ActionState,
} from "../../shared/api/bffClient";
import { AsyncPage } from "../../shared/components/AsyncStates";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { FilterSelect } from "../../shared/components/FilterSelect";
import { PageHeader } from "../../shared/components/PageHeader";
import {
  ACTION_STATE_COLORS,
  ACTION_STATE_LABELS,
  ACTION_TYPE_LABELS,
  formatDateTime,
  truncateHash,
} from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const PAGE_SIZE = 20;

const ACTION_STATE_OPTIONS = (Object.keys(ACTION_STATE_LABELS) as ActionState[]).map((value) => ({
  value,
  label: ACTION_STATE_LABELS[value],
}));

export default function ActionStatusPage() {
  const { tenant, region, role, can } = usePortal();
  const [searchParams, setSearchParams] = useSearchParams();

  const state = parsePageState(searchParams.get("state"));
  const actionState = (searchParams.get("actionState") as ActionState | null) ?? undefined;
  const page = Number(searchParams.get("page") ?? "1") || 1;
  const canRead = can("enforcement:read");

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

  const query = useQuery({
    queryKey: ["actions", tenant.id, region.id, role.id, state, actionState, page],
    queryFn: () =>
      listActions({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        state,
        actionState,
        page,
        pageSize: PAGE_SIZE,
      }),
    enabled: canRead,
  });

  const columns: DataTableColumn<Action>[] = [
    {
      key: "actionId",
      title: "处置指令",
      width: 220,
      render: (record) => (
        <Typography.Text code title={record.actionId}>
          {record.actionId}
        </Typography.Text>
      ),
    },
    {
      key: "deviceIdHash",
      title: "设备摘要",
      width: 200,
      render: (record) => (
        <Typography.Text code title={record.deviceIdHash}>
          {truncateHash(record.deviceIdHash)}
        </Typography.Text>
      ),
    },
    {
      key: "actionType",
      title: "动作",
      width: 130,
      render: (record) => (
        <Space direction="vertical" size={0}>
          <Typography.Text>{ACTION_TYPE_LABELS[record.actionType]}</Typography.Text>
          {record.target ? (
            <Typography.Text type="secondary">目标：{record.target}</Typography.Text>
          ) : null}
        </Space>
      ),
    },
    {
      key: "state",
      title: "状态",
      width: 140,
      render: (record) => (
        <Tag color={ACTION_STATE_COLORS[record.state]}>{ACTION_STATE_LABELS[record.state]}</Tag>
      ),
    },
    {
      key: "commandId",
      title: "命令 ID",
      width: 200,
      render: (record) => (
        <Typography.Text code title={record.commandId}>
          {truncateHash(record.commandId)}
        </Typography.Text>
      ),
    },
    {
      key: "ruleVersion",
      title: "规则版本",
      width: 100,
      render: (record) => record.ruleVersion,
    },
    {
      key: "rollbackState",
      title: "回滚状态",
      width: 140,
      render: (record) => record.rollbackState ?? "—",
    },
    {
      key: "createdAt",
      title: "创建时间",
      width: 210,
      render: (record) => formatDateTime(record.createdAt),
    },
    {
      key: "updatedAt",
      title: "更新时间",
      width: 210,
      render: (record) => formatDateTime(record.updatedAt),
    },
  ];

  return (
    <Space direction="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        title="处置状态"
        description={`跟踪异步处置指令的状态机结果，包含重试、回滚与失败信息。当前区域：${region.name}。`}
        extra={
          <Button onClick={() => void query.refetch()} disabled={!canRead}>
            刷新
          </Button>
        }
      />

      <Card size="small">
        <FilterSelect
          ariaLabel="按处置状态筛选"
          placeholder="全部处置状态"
          value={actionState}
          options={ACTION_STATE_OPTIONS}
          onChange={(value) => updateParam("actionState", value)}
          width={200}
        />
      </Card>

      <AsyncPage
        loading={query.isLoading}
        error={query.error}
        forbidden={!canRead}
        forbiddenTitle="无权限访问处置状态"
        loadingLabel="正在加载处置状态…"
        empty={query.data ? query.data.items.length === 0 : false}
        emptyTitle={actionState ? "没有符合筛选条件的处置指令" : "当前数据范围暂无处置指令"}
        emptyDescription={
          actionState
            ? "请调整处置状态筛选后重试。"
            : `${tenant.name} / ${region.name} 尚未产生处置指令。`
        }
        partial={query.data?.partial ?? false}
        failedRegions={query.data?.failedRegions ?? []}
        onRetry={() => void query.refetch()}
      >
        <DataTable<Action>
          caption="处置状态列表"
          columns={columns}
          rows={query.data?.items ?? []}
          rowKey={(record) => record.actionId}
          page={page}
          pageSize={PAGE_SIZE}
          total={query.data?.total ?? 0}
          onPageChange={(nextPage) => updateParam("page", String(nextPage))}
        />
      </AsyncPage>
    </Space>
  );
}
