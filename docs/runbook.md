# Runbook

部署、回滚与故障处置手册。所有生产变更必须先在 staging 验证，并记录变更单号。

## 1. 本地启动

```bash
docker compose -f deploy/compose/docker-compose.dev.yml up -d
make contract-check
make verify
```

前端：`cd frontend && pnpm install && pnpm dev`（端口 5173，`/api` 代理到 8080）。
控制面：`cd control-plane && ./mvnw spring-boot:run`（首次需生成 wrapper）。
数据面：`cd data-plane && go run ./cmd/dataplane`（端口 8081）。
算法：`cd algorithm && uv run pytest`。

## 2. 健康检查

| 组件 | 端点 | 期望 |
|---|---|---|
| 控制面 | `GET /api/v1/health` | 200，`status=UP` |
| 控制面 | `GET /actuator/health` | 200，`status=UP` |
| 数据面 | `GET /api/v1/health` | 200，`status=UP` |
| 冒烟 | `make smoke` | 两个端点均 PASS |

## 3. 发布

1. 确认主干 CI `verify` 与 `secret-scan` 全绿。
2. 由 release-please 生成版本 PR，合并后自动打 tag 并发布 Release。
3. Release 发布后，`release` workflow 自动构建并推送多架构镜像：
   - `ghcr.io/pinglife80/tcgp-control-plane:<tag>`
   - `ghcr.io/pinglife80/tcgp-data-plane:<tag>`
4. 同一 workflow 为每个镜像生成 SPDX JSON SBOM，使用 cosign keyless 签名并 attest，SBOM 上传到 Release assets。
5. 验证：
   ```bash
   cosign verify ghcr.io/pinglife80/tcgp-control-plane:<tag> \
     --certificate-identity-regexp 'https://github.com/pinglife80/TerminalComplianceGovernancePlatform' \
     --certificate-oidc-issuer https://token.actions.githubusercontent.com
   gh release download <tag> --pattern 'sbom-*.spdx.json'
   ```
6. staging 部署：`helm upgrade --install tcgp-staging deploy/helm/tcgp -n tcgp-staging -f values.staging.yaml --wait`。
7. 冒烟 + 核心 E2E 通过后，按 5% → 25% → 100% 灰度到区域。
8. 每档观察至少 30 分钟：错误率、P95 时延、处置成功率、对账差异。

## 4. 回滚

```bash
helm history tcgp-staging -n tcgp-staging
helm rollback tcgp-staging <REVISION> -n tcgp-staging --wait
```

- 回滚后必须重跑 `make smoke` 与区域对账检查。
- 数据库迁移只允许向前兼容；禁止在回滚中使用破坏性 down 脚本。
- 处置类变更回滚前先确认无进行中的阻断指令，避免状态悬挂。

## 5. 故障处置

| 现象 | 首查 | 处置 |
|---|---|---|
| 区域离线 | 节点心跳、网络链路 | 区域进入自治模式，恢复后 5 分钟内对账 |
| Kafka 积压 | 消费位点、分区倾斜、下游时延 | 扩容消费者或限流上游，禁止直接重置位点 |
| 处置不生效 | 回读结果、设备可达性、适配器日志 | 触发补偿回滚并升级告警，禁止重复下发同一 `command_id` |
| 中心不可达 | 控制面健康、数据库连接 | 区域按最后已知配置运行，禁止手工修改本地策略 |
| 审计链断裂 | 链域与序号连续性 | 立即冻结相关审计写入，按规范重建并记录事件 |

## 6. 值班与升级

- 一级响应：平台告警自动创建 Issue 并标注 `p:0`。
- 二级升级：30 分钟未恢复，通知安全与网络负责人。
- 三级升级：涉及数据主权、批量误阻断或审计不可用时立即上报。
- 所有处置必须留审计记录，事后 48 小时内补复盘。

## 7. 待补

- D1 部署形态确认后补充真实集群与命名空间。
- D6 确认后补充 GitHub Environments 与审批人。
- 生产域名、证书轮换周期与值班表在 M1 结束前补齐。

## 8. 项目看板

- 地址：https://github.com/users/pinglife80/projects/1
- 状态列：Backlog、This Week、In Progress、In Review、Done
- 自动加入：`Auto-add to project`，过滤器 `is:issue,pr is:open`
- 看板字段与视图变更需在 PR 中说明，保持与 playbook 2.5 状态机一致。
