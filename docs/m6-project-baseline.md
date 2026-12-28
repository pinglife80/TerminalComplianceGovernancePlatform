# M6 项目内交付基线与复验记录

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M6-BASE-001 |
| 版本 | V1.0 |
| 状态 | 已发布 |
| 适用基线 | 代码基线 `main@82542cd`（v0.11.1 之后的 M6 文档基线，2026-12-28）；发布制品基线 v0.11.1 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-28） |
| 发布日期 | 2026-12-28 |
| 关联文档 | [roadmap.md](roadmap.md)；[milestone-6-issues.md](milestone-6-issues.md)；[m3-target-env-execution-pack.md](m3-target-env-execution-pack.md)；[deployment-topologies.md](deployment-topologies.md)；[dev-verification-records.md](dev-verification-records.md) |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-28 | 建立 M6 项目内交付基线与复验记录：绑定 `main@82542cd` 与 v0.11.1 制品，登记 M6-02～M6-09 项目侧复验命令与结果，明确现场移交边界 | 开发者 | M6 项目基线 |

## 1. 目的与边界

本文记录 M6 进入 active 后项目内可执行的交付基线与复验证据，作为 M6-02～M6-10 的项目侧输入与现场移交清单入口：

- 目标形态已按 [ADR-0008](adr/0008-deployment-topologies.md)/[ADR-0010](adr/0010-minimal-production-modes.md) 固定：单区域小规模试点默认 Compose 单机 D 或 K3s 单节点 E（接受单机架构性能与冗余缺陷，逐环境风险接受）；高可用/中大规模选择 K8s A/B/C；
- 本文命令结果均为项目内/静态/本地标准组件证据，**不替代目标生产环境现场证据**，不宣称现场验收或生产验收通过；现场项按 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md) §1.5 移交清单与 §1.6 证据模板由使用方在环境具备时补充；
- D/E 量级与资源配额建议见 [deployment-topologies.md](deployment-topologies.md) §2.8；风险接受模板见 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md) §1.4。

## 2. 事实基线与制品

| 项 | 值 |
|---|---|
| 代码基线 | `main@82542cd`（PR #361 合并后；2026-12-28） |
| 发布制品基线 | `v0.11.1` |
| control-plane digest | `sha256:212123239f63a9d9c8086f94dce9b9dd56866790d76ccbdb39e12613f22545b4` |
| data-plane digest | `sha256:9519ae84c515810ff5778d5a13ff6c0e7fd487fa2c75f7da3b00bae18beb2794` |
| frontend digest | `sha256:f3564493d7f26b1babd129bffff1b9776217a1f20eadd957c188d36c6c849b99` |
| algorithm digest | `sha256:a0722184ac42da990172df4cc3a0bdaa62fa5def3b90a1a48ae7cba979617e7c` |

## 3. 项目内复验命令与结果（2026-12-28）

| 类别 | 命令 | 结果 | 边界 |
|---|---|---|---|
| 文档门禁 | `python3 scripts/check_docs.py` | PASS（规范索引、相对链接、元数据、修订记录、手册结构等全部通过） | 项目内 |
| 全量门禁 | `make verify-strict` | PASS（契约 26 OpenAPI/3 Proto/2 Event strict；前端、控制面、数据面 go test -race、算法 27 tests/86.17% 全绿） | 项目内 |
| Helm 校验 | `helm lint deploy/helm/tcgp` | PASS（1 chart linted，0 failed） | 项目内/静态 |
| 发布与部署脚本回归 | `python3 -m unittest scripts/release/test_helm.py scripts/release/test_argocd.py scripts/release/test_compose_prod.py scripts/release/test_k3s_single.py scripts/release/test_m3_multi_region.py scripts/release/test_observability.py scripts/release/test_capacity_model.py scripts/release/test_cost_model.py scripts/release/test_release_scripts.py scripts/release/test_terraform_skeleton.py scripts/release/test_release_workflow.py` | PASS（88 tests OK） | 项目内/静态/本地 |
| 发布产物校验（M6-09） | `bash scripts/release/verify-release.sh v0.11.1` | PASS（Release 非 draft/prerelease；7 个资产齐全；4 份 SBOM 为 SPDX-2.3；Chart 0.11.1；前端包含 index.html；4 个镜像 digest 与 Release Notes 一致；镜像架构与 cosign 校验按 `CHECK_IMAGES=1` 可选） | 项目内/发布制品基线 |
| 生产 K8s 静态预检（M6-02） | `CONTROL_DIGEST=... DATA_DIGEST=... FRONTEND_DIGEST=... FLYWAY_DIGEST=... CHECK_CLUSTER=0 bash scripts/release/preflight-production.sh` | PASS（helm lint 与 control-plane/data-plane/frontend 生产 profile 渲染均为不可变 digest；目标集群检查 SKIP） | 仅静态，不等于目标集群验收 |
| K3s 单节点静态预检（M6-02） | `CHECK_CLUSTER=0 CONTROL_DIGEST=... DATA_DIGEST=... FRONTEND_DIGEST=... FLYWAY_DIGEST=... DEVICE_CIDR=192.0.2.0/24 TCGP_DOMAIN=tcgp.internal REGION_DATA_HOST=region-data.internal DATA_PLANE_URL=https://region-data.internal bash scripts/release/preflight-k3s-single.sh` | PASS（TLS/规则/CIDR/NetworkPolicy/无明文端口/禁 demo 等静态约束通过；目标集群检查 SKIP） | 仅静态，不等于目标主机验收 |

> 说明：`FLYWAY_DIGEST` 取生产模板声明的 Flyway 不可变 digest；目标环境执行时以当次 `release-digests.txt` 与模板复核为准。`CHECK_CLUSTER=0` 的预检按脚本口径明确标注“目标环境未验证”。

## 4. 工作包项目侧对应与跟踪 Issue

| 工作包 | 跟踪 Issue | 项目内已交付/可复验基线 | 现场移交项（不阻塞项目交付，见执行包 §1.5） |
|---|---|---|---|
| M6-01 | [#360](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/360)（已随 PR #361 关闭） | 量级与配额建议（§2.8）、风险接受模板、现场移交清单、证据模板 | 使用方填写主机/IP、窗口、owner 并签署风险接受 |
| M6-02 | [#362](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/362) | D/E/A/B/C 部署配置、不可变 digest、静态预检、多区域模板回归（本文 §3） | 目标主机/集群部署、TLS 签发、3 区域隔离与回滚 |
| M6-03 | [#363](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/363) | OIDC/break-glass、Vault Transit KMS、HMAC 盐派生/轮换与禁桩断言（项目内测试随 verify-strict 通过） | 企业 IdP/AD、外部 KMS/Vault 现场联调与轮换演练 |
| M6-04 | [#364](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/364) | 指标/日志/追踪/告警规则/降级、SLO 与 SSE 规则（observability 脚本回归通过，本文 §3） | APM 与外部告警/通知通道接入与演练 |
| M6-05 | [#365](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/365) | 容量模型、合成负载脚本与 10,000 终端短时基线（capacity_model 测试通过）；D/E 量级建议 | 目标硬件 10 万终端/50,000 EPS、24h 稳态与 Syslog 队列复验（#269、#307） |
| M6-06 | [#366](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/366) | 自治对账、混沌与备份恢复/重建脚本及本地演练证据（M3/M5 归档） | 真实 72h 断网、主备切换（#270）、Chaos Mesh 四场景、RPO/RTO 证据 |
| M6-07 | [#367](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/367) | 审计冷热归档与 WORM 替身、删除审批/证明、准入模拟器与 live NAC 适配（项目内测试随 verify-strict 通过） | 真实 WORM 桶与留存合规评审、现网 NAC/DHCP/RADIUS、多厂商真机（#319） |
| M6-08 | [#368](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/368) | 行为基线治理（异常只告警）、合规标准库、门户定制/SSE/双语、成本模型（cost_model 与前端测试通过） | 生产数据口径误报/漂移、条款覆盖评审、真实成本数据 |
| M6-09 | [#369](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/369) | `verify-release.sh v0.11.1` PASS（资产/SBOM/Chart/digest）；发布工作流门禁与审批链路已执行（PR #361 CI run 52247937322 全绿） | 目标最终发布版本与运行制品一致性、漏洞 SLA 阻断证据、D8 复核留痕 |
| M6-10 | [#370](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/370) | 项目内交付基线与残余风险清单（本文）；Go/No-Go 检查清单与手册评审模板（runbook 附录 B/E） | 试点双跑 ≥4 周、回滚 ≤30 分钟、合规材料评审、人工抽查与 Go/No-Go 签署 |

## 5. 复现命令

```bash
# 文档与全量门禁
python3 scripts/check_docs.py
make verify-strict

# 发布与部署基线
helm lint deploy/helm/tcgp
python3 -m unittest \
  scripts/release/test_helm.py scripts/release/test_argocd.py \
  scripts/release/test_compose_prod.py scripts/release/test_k3s_single.py \
  scripts/release/test_m3_multi_region.py scripts/release/test_observability.py \
  scripts/release/test_capacity_model.py scripts/release/test_cost_model.py \
  scripts/release/test_release_scripts.py scripts/release/test_terraform_skeleton.py \
  scripts/release/test_release_workflow.py
bash scripts/release/verify-release.sh v0.11.1

# 生产与单节点静态预检（CHECK_CLUSTER=0 仅静态；目标环境改为 1 并指定上下文）
CONTROL_DIGEST=sha256:<64位> DATA_DIGEST=sha256:<64位> \
FRONTEND_DIGEST=sha256:<64位> FLYWAY_DIGEST=sha256:<64位> \
CHECK_CLUSTER=0 bash scripts/release/preflight-production.sh

CHECK_CLUSTER=0 CONTROL_DIGEST=sha256:<64位> DATA_DIGEST=sha256:<64位> \
FRONTEND_DIGEST=sha256:<64位> FLYWAY_DIGEST=sha256:<64位> \
DEVICE_CIDR=192.0.2.0/24 TCGP_DOMAIN=tcgp.internal \
REGION_DATA_HOST=region-data.internal DATA_PLANE_URL=https://region-data.internal \
bash scripts/release/preflight-k3s-single.sh
```

## 6. 未完成边界

- 目标生产环境/目标主机、真实企业 IdP/AD、外部 KMS/Vault、APM/告警通道、WORM 桶、现网 NAC 与多厂商真机等现场证据未产生，均为**现场移交项**（[m3-target-env-execution-pack.md](m3-target-env-execution-pack.md) §1.5）；
- 本文不构成目标环境容量/SLO、HA/灾备、现网准入、WORM 留存合规或单区域试点上线 Go/No-Go 通过声明；
- 后续现场证据补齐时按执行包 §1.6 模板登记并绑定当次 SHA/digest，不得以本文项目内结果替代。
