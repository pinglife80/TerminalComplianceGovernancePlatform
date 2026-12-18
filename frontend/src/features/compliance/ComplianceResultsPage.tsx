import { useQuery } from "@tanstack/react-query";
import { Button, Card, Skeleton, Space, Tag, Typography } from "antd";
import type { TableProps } from "antd";
import { Suspense } from "react";
import { useSearchParams } from "react-router-dom";
import {
  listComplianceResults,
  parsePageState,
  type ComplianceResult,
  type RiskLevel,
  type Verdict,
} from "../../shared/api/bffClient";
import { AsyncPage } from "../../shared/components/AsyncStates";
import { DeferredTable } from "../../shared/components/DeferredTable";
import { FilterSelect } from "../../shared/components/FilterSelect";
import { PageHeader } from "../../shared/components/PageHeader";
import {
  RISK_LEVEL_COLORS,
  RISK_LEVEL_LABELS,
  VERDICT_COLORS,
  VERDICT_LABELS,
  formatDateTime,
  truncateHash,
} from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const PAGE_SIZE = 20;

const VERDICT_OPTIONS: readonly { value: Verdict; label: string }[] = [
  { value: "PASS", label: "通过" },
  { value: "FAIL", label: "不合规" },
  { value: "UNKNOWN", label: "未知" },
];

const RISK_OPTIONS: readonly { value: RiskLevel; label: string }[] = [
  { value: "LOW", label: "低" },
  { value: "MEDIUM", label: "中" },
  { value: "HIGH", label: "高" },
  { value: "CRITICAL", label: "严重" },
];

export default function ComplianceResultsPage() {
  const { tenant, region, can } = usePortal();
  const [searchParams, setSearchParams] = useSearchParams();

  const state = parsePageState(searchParams.get("state"));
  const verdict = (searchParams.get("verdict") as Verdict | null) ?? undefined;
  const riskLevel = (searchParams.get("riskLevel") as RiskLevel | null) ?? undefined;
  const page = Number(searchParams.get("page") ?? "1") || 1;
  const canRead = can("device:read");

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
    queryKey: ["compliance-results", tenant.id, region.id, state, verdict, riskLevel, page],
    queryFn: () =>
      listComplianceResults({
        tenantId: tenant.id,
        regionId: region.id,
        state,
        verdict,
        riskLevel,
        page,
        pageSize: PAGE_SIZE,
      }),
    enabled: canRead,
  });

  const columns: TableProps<ComplianceResult>["columns"] = [
    {
      title: "结果 ID",
      dataIndex: "resultId",
      key: "resultId",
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
      title: "检测结论",
      dataIndex: "verdict",
      key: "verdict",
      width: 110,
      render: (value: Verdict) => (
        <Tag color={VERDICT_COLORS[value]}>{VERDICT_LABELS[value]}</Tag>
      ),
    },
    {
      title: "风险级别",
      dataIndex: "riskLevel",
      key: "riskLevel",
      width: 110,
      render: (value: RiskLevel) => (
        <Tag color={RISK_LEVEL_COLORS[value]}>{RISK_LEVEL_LABELS[value]}</Tag>
      ),
    },
    {
      title: "命中规则",
      key: "rule",
      width: 260,
      render: (_value, record) => (
        <Space direction="vertical" size={0}>
          <Typography.Text>{record.ruleId}</Typography.Text>
          <Typography.Text type="secondary">{record.ruleVersion}</Typography.Text>
        </Space>
      ),
    },
    {
      title: "匹配证据（已脱敏）",
      dataIndex: "matchedEvidence",
      key: "matchedEvidence",
      width: 300,
      render: (value: string[] | undefined) =>
        value && value.length > 0 ? value.join("；") : "—",
    },
    {
      title: "评估时间",
      dataIndex: "evaluatedAt",
      key: "evaluatedAt",
      width: 210,
      render: (value: string) => formatDateTime(value),
    },
  ];

  const hasFilter = Boolean(verdict || riskLevel);

  return (
    <Space direction="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        title="检测结果"
        description={`检测结果按区域隔离展示，证据字段已在服务端脱敏。当前区域：${region.name}。`}
        extra={
          <Button onClick={() => void query.refetch()} disabled={!canRead}>
            刷新
          </Button>
        }
      />

      <Card size="small">
        <Space wrap>
          <FilterSelect
            ariaLabel="按检测结论筛选"
            placeholder="全部结论"
            value={verdict}
            options={VERDICT_OPTIONS}
            onChange={(value) => updateParam("verdict", value)}
          />
          <FilterSelect
            ariaLabel="按风险级别筛选"
            placeholder="全部风险级别"
            value={riskLevel}
            options={RISK_OPTIONS}
            onChange={(value) => updateParam("riskLevel", value)}
            width={180}
          />
        </Space>
      </Card>

      <AsyncPage
        loading={query.isLoading}
        error={query.error}
        forbidden={!canRead}
        forbiddenTitle="无权限访问检测结果"
        loadingLabel="正在加载检测结果…"
        empty={query.data ? query.data.items.length === 0 : false}
        emptyTitle={hasFilter ? "没有符合筛选条件的检测结果" : "当前数据范围暂无检测结果"}
        emptyDescription={
          hasFilter
            ? "请调整结论或风险级别筛选后重试。"
            : `${tenant.name} / ${region.name} 尚未产生检测结果。`
        }
        partial={query.data?.partial ?? false}
        failedRegions={query.data?.failedRegions ?? []}
        onRetry={() => void query.refetch()}
      >
        <Suspense fallback={<Skeleton active paragraph={{ rows: 6 }} />}>
          <DeferredTable<ComplianceResult>
            rowKey="resultId"
            size="middle"
            columns={columns}
            dataSource={query.data?.items ?? []}
            scroll={{ x: 1360 }}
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
