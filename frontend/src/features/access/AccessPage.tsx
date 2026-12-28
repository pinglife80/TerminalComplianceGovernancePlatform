import { localized, tr } from "../../shared/portal/text";
import { useQuery } from "@tanstack/react-query";
import { Alert, Card, Descriptions, Space, Tag, Typography } from "antd";
import { getAccessOverview, type AccessOverview } from "../../shared/api/bffClient";
import { AsyncPage } from "../../shared/components/AsyncStates";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { InfoNotice } from "../../shared/components/InfoNotice";
import { PageHeader } from "../../shared/components/PageHeader";
import { usePortal } from "../../shared/portal/PortalContext";

const ROLE_LABELS: Record<string, string> = localized({
  ADMIN: "中心管理员",
  OPERATOR: "区域运营",
  AUDITOR: "审计员",
  VIEWER: "只读观察员",
});

const PERMISSION_LABELS: Record<string, string> = localized({
  "device:read": "设备查看",
  "device:write": "设备维护",
  "device:sensitive:read": "设备明文查看",
  "rule:read": "规则查看",
  "rule:write": "规则发布",
  "policy:read": "策略查看",
  "policy:write": "策略维护",
  "node:read": "节点查看",
  "node:write": "节点治理",
  "tenant:read": "租户查看",
  "tenant:write": "租户初始化",
  "region:read": "区域配置查看",
  "region:write": "区域配置维护",
  "config:read": "配置版本查看",
  "config:write": "配置版本发布（仅管理员）",
  "datasource:read": "数据源查看",
  "datasource:write": "数据源维护",
  "task:read": "采集任务查看",
  "task:write": "采集任务维护",
  "list:read": "名单查看",
  "list:write": "名单维护",
  "enforcement:read": "处置查看",
  "enforcement:execute": "处置执行",
  "alert:read": "告警查看",
  "alert:write": "告警处理",
  "audit:read": "审计查看",
  "audit:export": "审计导出",
  "audit:archive": "审计归档",
  "audit:archive:delete": "审计到期删除审批",
  "false_positive:read": "误报复核查看",
  "false_positive:write": "误报标记与解封",
  "report:read": "报表查看",
  "report:write": "报表订阅维护",
  "report:export": "报表导出",
  "model:read": "模型治理查看",
  "model:write": "模型发布与回滚（仅管理员）",
  "control:emergency_stop": "急停开关操作",
  "auth:breakglass": "应急登录",
  "access:read": "权限概览查看",
});

function roleLabel(role: string): string {
  return ROLE_LABELS[role] ?? role;
}

function permissionTag(permission: string) {
  const label = PERMISSION_LABELS[permission];
  return (
    <Tag key={permission} title={label ?? permission}>
      {permission}
    </Tag>
  );
}

export default function AccessPage() {
  const { tenant, region, role, can } = usePortal();
  const canRead = can("access:read");
  const context = { tenantId: tenant.id, regionId: region.id, role: role.id };

  const query = useQuery({
    queryKey: ["access-overview", tenant.id, region.id, role.id],
    queryFn: () => getAccessOverview(context),
    enabled: canRead,
  });

  const overview: AccessOverview | undefined = query.data;

  const roleColumns: DataTableColumn<AccessOverview["roleMatrix"][number]>[] = [
    {
      key: "role",
      title: tr("平台角色"),
      width: 200,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Typography.Text strong>{roleLabel(record.role)}</Typography.Text>
          <Typography.Text code>{record.role}</Typography.Text>
        </Space>
      ),
    },
    {
      key: "count",
      title: tr("权限数"),
      width: 90,
      render: (record) => record.permissions.length,
    },
    {
      key: "permissions",
      title: tr("权限点（resource:action）"),
      render: (record) => (
        <Space wrap size={[4, 4]}>
          {record.permissions.map((permission) => permissionTag(permission))}
        </Space>
      ),
    },
  ];

  const mappingColumns: DataTableColumn<AccessOverview["groupMappings"][number]>[] = [
    {
      key: "group",
      title: tr("IdP 用户组"),
      width: 240,
      render: (record) => <Typography.Text code>{record.group}</Typography.Text>,
    },
    {
      key: "role",
      title: tr("映射平台角色"),
      width: 200,
      render: (record) => (
        <Tag color={record.role === "ADMIN" ? "blue" : undefined}>
          {roleLabel(record.role)}（{record.role}）
        </Tag>
      ),
    },
    {
      key: "rule",
      title: tr("约束说明"),
      render: (record) => {
        const parts: string[] = [];
        if (record.role === "ADMIN") {
          parts.push(tr("ADMIN 组必须独占"));
        }
        if (overview?.mfaRequiredRoles.includes(record.role)) {
          parts.push(tr("需要 MFA/强认证 amr 声明"));
        }
        if (parts.length === 0) {
          parts.push(tr("按组映射授权；未匹配组默认拒绝"));
        }
        return parts.join("；");
      },
    },
  ];

  return (
    <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.access"
        description={tr("企业 IdP 管理用户与组成员，平台按 OIDC 组映射授权；本页只读展示当前租户/区域的角色-权限矩阵与组映射。当前数据范围：__p0__ / __p1__。", { p0: tenant.name, p1: region.name })}
      />

      <InfoNotice title={tr("IdP 组映射模式（只读）")}>
        <Space orientation="vertical" size={2}>
          <span>
            {tr("平台不持久化用户口令与成员列表，用户增删改、组成员关系与登录认证由企业 IdP 负责； 平台仅按组映射授予内置角色，未匹配组默认拒绝，ADMIN 组必须独占，ADMIN/AUDITOR 需要 MFA 强认证声明。")}</span>
          <span>{tr("本页不请求或展示跨租户用户、用户口令/令牌、会话 Cookie 或 L3 字段明文。")}</span>
        </Space>
      </InfoNotice>

      <AsyncPage
        loading={canRead && query.isLoading}
        error={query.error}
        forbidden={!canRead}
        forbiddenTitle={tr("无权限访问用户与权限管理")}
        loadingLabel={tr("正在加载用户与权限只读概览…")}
        empty={!query.isLoading && !query.error && Boolean(overview) && (overview?.roleMatrix?.length ?? 0) === 0}
        emptyTitle={tr("暂无可展示的权限信息")}
        emptyDescription={tr("当前数据范围暂无角色与组映射信息。")}
        partial={Boolean((query.data as { partial?: boolean } | undefined)?.partial)}
        failedRegions={((query.data as { failedRegions?: string[] } | undefined)?.failedRegions) ?? []}
        onRetry={() => void query.refetch()}
      >
        {overview ? (
          <>
            <Card size="small" title={tr("当前身份与数据范围")}>
              <Descriptions
                size="small"
                column={{ xs: 1, sm: 2 }}
                items={[
                  { key: "userId", label: tr("用户标识"), children: overview.userId },
                  {
                    key: "tenant",
                    label: tr("租户"),
                    children: `${tenant.name}（${overview.tenantId}）`,
                  },
                  {
                    key: "region",
                    label: tr("区域"),
                    children: `${region.name}（${overview.regionId}）`,
                  },
                  {
                    key: "roles",
                    label: tr("当前角色"),
                    children: (
                      <Space wrap size={[4, 4]}>
                        {overview.roles.map((item) => (
                          <Tag key={item} color="blue">
                            {roleLabel(item)}（{item}）
                          </Tag>
                        ))}
                      </Space>
                    ),
                  },
                  {
                    key: "effective",
                    label: tr("有效权限数"),
                    children: overview.effectivePermissions.length,
                  },
                  {
                    key: "managementMode",
                    label: tr("管理方式"),
                    children: tr("__p0__（IdP 组映射）", { p0: overview.managementMode }),
                  },
                  {
                    key: "oidc",
                    label: tr("OIDC 状态"),
                    children: overview.oidcEnabled ? (
                      <Tag color="success">{tr("已启用")}</Tag>
                    ) : (
                      <Tag color="orange">{tr("当前环境未启用（开发/测试受信任请求头）")}</Tag>
                    ),
                  },
                  {
                    key: "identitySource",
                    label: tr("身份来源"),
                    children: <Typography.Text code>{overview.identitySource}</Typography.Text>,
                  },
                  {
                    key: "claims",
                    label: tr("声明字段"),
                    children: tr("组=__p0__ / 租户=__p1__ / 区域=__p2__", { p0: overview.groupClaim, p1: overview.tenantClaim, p2: overview.regionClaim }),
                  },
                  {
                    key: "mfa",
                    label: tr("需要 MFA 的角色"),
                    children: (
                      <Space wrap size={[4, 4]}>
                        {overview.mfaRequiredRoles.map((item) => (
                          <Tag key={item}>{item}</Tag>
                        ))}
                      </Space>
                    ),
                  },
                ]}
              />
            </Card>

            <Card size="small" title={tr("角色权限矩阵")}>
              <DataTable
                caption={tr("角色权限矩阵")}
                columns={roleColumns}
                rows={overview.roleMatrix}
                rowKey={(record) => record.role}
                page={1}
                pageSize={overview.roleMatrix.length || 1}
                total={overview.roleMatrix.length}
                onPageChange={() => undefined}
              />
            </Card>

            <Card size="small" title={tr("OIDC 组映射（只读）")}>
              <DataTable
                caption={tr("OIDC 组映射")}
                columns={mappingColumns}
                rows={overview.groupMappings}
                rowKey={(record) => record.group}
                page={1}
                pageSize={overview.groupMappings.length || 1}
                total={overview.groupMappings.length}
                onPageChange={() => undefined}
              />
            </Card>

            <Alert
              type="warning"
              showIcon
              title={tr("权限边界与审计")}
              description={overview.boundary}
            />
          </>
        ) : null}
      </AsyncPage>
    </Space>
  );
}
