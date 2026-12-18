import { useQuery } from "@tanstack/react-query";
import { Button, Card, Skeleton, Space, Tag, Typography } from "antd";
import type { TableProps } from "antd";
import { Suspense } from "react";
import { useSearchParams } from "react-router-dom";
import {
  listActions,
  parsePageState,
  type Action,
  type ActionState,
  type ActionType,
} from "../../shared/api/bffClient";
import { AsyncPage } from "../../shared/components/AsyncStates";
import { DeferredTable } from "../../shared/components/DeferredTable";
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
  const { tenant, region, can } = usePortal();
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
    queryKey: ["actions", tenant.id, region.id, state, actionState, page],
    queryFn: () =>
      listActions({
        tenantId: tenant.id,
        regionId: region.id,
        state,
        actionState,
        page,
        pageSize: PAGE_SIZE,
      }),
    enabled: canRead,
  });

  const columns: TableProps<Action>["columns"] = [
    {
      title: "处置指令",
      dataIndex: "actionId",
      key: "actionId",
      width: 220,
      render: (value: string) => (
        <Typography.Text code title={value}>
          {value}
        </Typography.Text>
      ),
    },
    {
      title: "设备摘要",
      dataIndex: "deviceIdHash",
      key: "deviceIdHash",
      width: 200,
      render: (value: string) => (
        <Typography.Text code title={value}>
          {truncateHash(value)}
        </Typography.Text>
      ),
    },
    {
      title: "动作",
      dataIndex: "actionType",
      key: "actionType",
      width: 130,
      render: (value: ActionType, record) => (
        <Space direction="vertical" size={0}>
          <Typography.Text>{ACTION_TYPE_LABELS[value]}</Typography.Text>
          {record.target ? (
            <Typography.Text type="secondary">目标：{record.target}</Typography.Text>
          ) : null}
        </Space>
      ),
    },
    {
      title: "状态",
      dataIndex: "state",
      key: "state",
      width: 140,
      render: (value: ActionState) => (
        <Tag color={ACTION_STATE_COLORS[value]}>{ACTION_STATE_LABELS[value]}</Tag>
      ),
    },
    {
      title: "命令 ID",
      dataIndex: "commandId",
      key: "commandId",
      width: 200,
      render: (value: string) => (
        <Typography.Text code title={value}>
          {truncateHash(value)}
        </Typography.Text>
      ),
    },
    {
      title: "规则版本",
      dataIndex: "ruleVersion",
      key: "ruleVersion",
      width: 100,
    },
    {
      title: "回滚状态",
      dataIndex: "rollbackState",
      key: "rollbackState",
      width: 140,
      render: (value: string | null | undefined) => value ?? "—",
    },
    {
      title: "创建时间",
      dataIndex: "createdAt",
      key: "createdAt",
      width: 210,
      render: (value: string) => formatDateTime(value),
    },
    {
      title: "更新时间",
      dataIndex: "updatedAt",
      key: "updatedAt",
      width: 210,
      render: (value: string) => formatDateTime(value),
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
        <Suspense fallback={<Skeleton active paragraph={{ rows: 6 }} />}>
          <DeferredTable<Action>
            rowKey="actionId"
            size="middle"
            columns={columns}
            dataSource={query.data?.items ?? []}
            scroll={{ x: 1640 }}
            pagination={{
              current: page,
              pageSize: PAGE_SIZE,
              total: query.data?.total ?? 0,
              showSizeChanger: false,
              onChange: (nextPage) => updateParam("page", String(nextPage)),
            }}
          />
        </Suspense>
      </AsyncPage>
    </Space>
  );
}
