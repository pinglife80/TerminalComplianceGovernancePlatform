# 终端合规治理平台 单人 GitHub 敏捷开发工程指南（AI 可执行版）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-PLAY-001 |
| 版本 | V2.4 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；十一份项目规范（五份基础规范 V1.2、六份专项规范 V1.0） |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-29） |
| 发布日期 | 2026-12-29 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md；docs/user-manual.md；docs/dev-verification-records.md |
| 适用对象 | 1 人开发者 + 1 个 AI 编码助手 |
| 项目等级 | L3 |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V2.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V2.0 | 2026-12-27 | 前端技术栈基线同步为 React 19 / Ant Design 6 / Vite 8（ADR-0017）并补充前端包体/审计门禁 | 开发者 | 工程基线 |
| V2.1 | 2026-12-27 | 同步运维管理手册 V2.0 与新增系统用户使用手册 TCGP-UM-001（文档清单、D3/D5 规则、§15 自检清单） | 开发者 | 文档规则 |
| V2.2 | 2026-12-28 | 手册重构同步：运维手册 V3.0、用户手册 V2.0、新增开发态功能与验证记录文档（docs/dev-verification-records.md），更新文档地图 | 开发者 | 文档规则 |
| V2.3 | 2026-12-29 | 控制面技术栈基线同步为 Java 17 + Spring Boot 4.2.1（ADR-0018） | 架构组 | 工程基线 |
| V2.4 | 2026-12-29 | 控制面 Maven Wrapper 入库（Maven 3.9.11，only-script），同步 P0.0/P0.6 说明 | 开发者 | 工程基线 |

> 本文件是操作手册，不是理念介绍。每个步骤都有前置条件、可复制命令、验收命令与失败处理。
> V2.0 已从“Node 单包模板”改为“多语言 monorepo + 中心/区域部署 + L3 安全要求”，与当前项目技术栈和十一份规范对齐。

**执行顺序速查**

| 场景 | 执行章节 | 结束标志 |
|---|---|---|
| 首次接入 | 0.4 → 0.5 → 1 → P0.1 … P0.11 | 第 15 节全部 PASS |
| 每个工作日 | P1 → P2 → P3 → P4 → P5 → P6 | PR 已 squash 合并、Issue 已关闭 |
| 发版 | P7 常规发布 | 平台 Release、镜像与 Helm Chart 已生成 |
| 线上异常 | P7 回滚 | 已回滚到上一稳定版本，告警恢复 |
| Git 操作出错 | P8 异常处理 | 分支/提交历史已恢复 |

**目录**：0 执行契约 · 1 项目分级 · 2 规范基线 · 3 初始化 P0 · 4 日常执行 P1–P8 · 5 质量门禁 · 6 周期任务 · 7 文档规则 · 8 AI 协作 · 9 模板附录 · 10 数据与迁移 · 11 环境与配置 · 12 可观测性 · 13 供应链 · 14 发布兼容 · 15 自检清单

---

## 0. 执行契约（AI 必读，人类可跳过）

### 0.1 四条硬约束

1. **只执行本文件定义的流程动作**。不要自行发明流程、目录或审批环节；需要新增时先改本文件并走 PR。
2. **不可逆或影响远端的操作必须先获得人类显式确认**：`git push --force`、删除分支/标签、修改分支保护、写入 Secrets、创建 Release/tag、删除 Issue、修改仓库可见性、合并 Dependabot 大版本、变更生产环境。
3. **每一步必须跑验收命令并回传结果**。验收 FAIL 时不得进入下一步，应就地修复或停止并报告。
4. **涉及处置、审计、数据主权、密钥、契约、规则、模型、数据库的改动必须叠加对应规范**：除本文件 G1–G4 外，还必须满足《后端代码编写最佳实践规范》《系统测试最佳实践规范》《项目部署运维最佳实践规范》《数据安全与数据治理最佳实践规范》《接口与事件契约最佳实践规范》《规则 DSL 与规则运营最佳实践规范》《设备适配与处置执行最佳实践规范》《算法与模型治理最佳实践规范》《数据库设计与迁移最佳实践规范》的相关条款。

### 0.2 占位符

| 占位符 | 含义 | 本项目默认值 |
|---|---|---|
| `${OWNER}` | GitHub 用户名或组织名 | 从 `gh api user --jq .login` 获取 |
| `${REPO}` | 仓库名 | 必填 |
| `${BASE}` | 主干分支 | `main` |
| `${LEVEL}` | 项目等级 | `L3`（固定） |
| `${FE}` | 前端包管理器 | `pnpm` |
| `${JAVA}` | 控制面构建命令 | `cd control-plane && ./mvnw`（在仓库根执行） |
| `${GO}` | 数据面工具 | `go` |
| `${PY}` | 算法服务工具 | `uv` |
| `${HELM}` | Helm 命令 | `helm` |
| `${KUBE}` | Kubernetes 命令 | `kubectl` |

### 0.3 输出格式（AI 每步必须按此回传）

```
[P0.6] 动作：接入多语言 CI
命令：git push && gh run list --workflow=ci.yml --limit 1
结果：run 123456 success；verify / secret-scan 均通过
验收：PASS（make verify 退出码 0）
```

### 0.4 项目配置（已确认，写入 CONTRIBUTING.md 顶部）

| # | 问题 | 本项目答案 |
|---|---|---|
| 1 | 语言与框架 | 前端 React 19 + TypeScript 5 + Ant Design 6 + Vite 8；控制面 Java 17 + Spring Boot 4.2.1（ADR-0018）；数据面 Go 1.26；算法 Python 3.11 |
| 2 | 包管理器 | 前端 `pnpm`；控制面 Maven Wrapper；数据面 Go modules；算法 `uv` |
| 3 | 仓库形态 | monorepo |
| 4 | 是否有外部用户 | 有：安全运营、审计、区域运维、依赖方，因此定为 **L3** |
| 5 | 部署产物 | 中心与区域容器镜像、Helm Chart、数据库迁移包 |
| 6 | 默认分支 | `main` |
| 7 | 发布节奏 | 平台每周一个版本；区域按 5% → 25% → 100% 灰度；紧急修复走 patch |
| 8 | 是否已有仓库与历史 | 已有设计文档与规范，代码从 P0 开始初始化 |
| 9 | 是否公开 | 已确认 **public**（2026-12-18，见 D6）；可见性不降低脱敏要求，任何情况下都执行 2.8 与 2.8.8 全量脱敏 |

### 0.5 环境自检（P0.0，每次会话开始执行）

```bash
gh --version          # >= 2.40
gh auth status        # 含 repo, workflow, project
git --version
node --version && pnpm --version
java --version && (cd control-plane && ./mvnw --version)   # Maven Wrapper 已入库（Maven 3.9.11）
go version
python3 --version && uv --version
docker --version
kubectl version --client && helm version
pre-commit --version
```

验收：所需工具均存在且版本满足项目要求；`gh auth status` 含 `project` 与 `workflow` scope。
失败处理：`gh auth refresh -s project,workflow`；其余工具按 `CONTRIBUTING.md` 的安装命令补齐。

---

## 1. 项目分级与流程裁剪

### 1.1 判定

| 维度 | 本项目 | 得分 |
|---|---|---|
| 代码规模 | 多语言 monorepo，预计 ≥ 5k 行且 ≥ 3 个包 | 1 |
| 使用者 | 安全运营、审计、区域运维等外部用户 | 1 |
| 运行环境 | 中心 + 多区域生产部署 | 1 |

合计 3 分 → **L3**。

### 1.2 L3 必须启用的流程项

| 流程项 | 要求 |
|---|---|
| Issue 驱动 + 模板 | 必须 |
| main 分支保护 + CI 必过 | 必须 |
| Conventional Commits + commitlint | 必须 |
| PR 自我评审 + 冷却期 | 必须 |
| 自动 CHANGELOG / Release | 必须 |
| Dependabot + 密钥扫描 | 必须 |
| CodeQL / 静态安全扫描 | 必须，覆盖 Java/Go/TS/Python |
| ADR 目录与模板 | 必须 |
| 集成/E2E 测试 | 核心路径 + 冒烟脚本 |
| Runbook（部署/回滚） | 必须 |
| staging 环境 + 发布审批 | 必须 |
| 每两周复盘 | 必须 |
| 技术债配额 | 20% 容量 |
| 处置/审计/数据主权变更 | 额外风险评审，见第 5 节 G4 |

**无论等级，永远开启**：main 保护、Issue 入口、CI 必过。

---

## 2. 规范基线

### 2.1 分支命名

```
正则：^(feat|fix|docs|chore|refactor|perf|test|ci)/[0-9]+-[a-z0-9][a-z0-9-]{2,40}$
示例：feat/128-device-identity-merge
```

- 数字段必须是 Issue 号；无 Issue 先建 Issue。
- 分支存活上限 3 天；超期拆 Issue 并重建。
- 禁止 `develop`、`release/*`、`hotfix/*` 常驻分支；热修走 `fix/<issue>-hotfix-<描述>`。
- 涉及控制面、数据面、契约、部署的改动必须在分支名描述中体现范围，例如 `feat/210-enforcement-idempotency`。

### 2.2 提交信息

```
正则：^(feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert)(\([a-z0-9-]+\))?!?: .{1,60}$
```

- 合并到 `${BASE}` 的 Squash 标题必须合规；release-please 只读主干提交。
- 破坏性变更用 `feat!:` 或 footer `BREAKING CHANGE:`。
- 一次提交只做一件事；提交前必须通过 G1。

### 2.3 标签全集

| name | color | 语义 |
|---|---|---|
| `type:feature` | `1D76DB` | 新功能 |
| `type:bug` | `D73A4A` | 缺陷 |
| `type:tech-debt` | `FBCA04` | 技术债 |
| `type:docs` | `0E8A16` | 文档 |
| `type:chore` | `C5DEF5` | 杂务/依赖 |
| `area:frontend` | `5319E7` | 前端门户 |
| `area:control` | `006B75` | 控制面 |
| `area:data` | `0E8A16` | 数据面 |
| `area:algo` | `6F42C1` | 算法服务 |
| `area:contracts` | `0052CC` | OpenAPI/Proto/事件契约 |
| `area:deploy` | `BFD4F2` | 部署、Helm、基础设施 |
| `area:security` | `B60205` | 安全、审计、数据主权 |
| `p:0` | `B60205` | 阻塞，立即处理 |
| `p:1` | `D93F0B` | 本迭代必须完成 |
| `p:2` | `FBCA04` | 有空再做 |
| `risk:high` | `8B0000` | 处置、审计、数据主权、密钥等高风险变更 |
| `status:blocked` | `5319E7` | 被外部阻塞 |
| `status:needs-decision` | `8B4BC4` | 需人类决策 |
| `source:ai` | `BFD4F2` | AI 助手创建 |
| `good-first` | `7057FF` | 适合碎片时间 |

规则：状态用 Projects 的 Status 字段表达；标签只表达类型、领域、优先级、风险与阻塞。

### 2.4 目录与文件清单

| 路径 | 作用 |
|---|---|
| `README.md` | 定位 + 5 分钟跑起来 + 目录地图 |
| `CONTRIBUTING.md` | 项目配置 + 分支/提交/本地命令约定 |
| `CHANGELOG.md` | 自动生成，禁止手写 |
| `frontend/` | React 19 + TS + AntD 6 + Vite 8 门户 |
| `control-plane/` | Java 17 + Spring Boot 4.2.1 控制面（ADR-0018） |
| `data-plane/` | Go 1.26 数据面 |
| `algorithm/` | Python 3.11 算法服务 |
| `contracts/openapi/` | REST 契约 |
| `contracts/proto/` | gRPC 契约 |
| `contracts/events/` | Kafka 事件 Schema |
| `deploy/helm/` | 中心/区域 Helm Chart |
| `deploy/argocd/` | GitOps 应用清单 |
| `infra/terraform/` | 基础设施即代码 |
| `tests/e2e/` | 端到端测试 |
| `tests/perf/` | 性能与容量脚本 |
| `tests/chaos/` | 混沌与断网演练 |
| `tests/security/` | 安全测试与扫描配置 |
| `docs/adr/` | 架构决策记录 |
| `docs/design/` | 跨模块设计 |
| `docs/runbook.md` | 系统运维管理手册（Runbook，TCGP-RB-001） |
| `docs/user-manual.md` | 系统用户使用手册（TCGP-UM-001） |
| `docs/dev-verification-records.md` | 开发态功能与验证记录（TCGP-DVR-001，历史证据） |
| `docs/metrics.md` | 研发与运维度量 |
| `规范/` | 十一份项目最佳实践规范（基础 5 份 + 专项 6 份） |
| `.github/labels.txt` | 标签初始化源数据 |
| `.github/workflows/ci.yml` | PR/主干门禁 |
| `.github/workflows/release.yml` | 自动版本与发布 |
| `.github/workflows/codeql.yml` | 多语言安全扫描 |
| `.github/dependabot.yml` | 多生态依赖更新 |
| `.github/ISSUE_TEMPLATE/*.yml` | Issue Form ×3 |
| `.github/pull_request_template.md` | PR 模板 |
| `Makefile` | 根级统一门禁入口（`verify`/`contract-check`/`smoke`） |
| `protection-basic.json` / `protection.json` | 分支保护配置 |
| `security.json` | 仓库安全能力配置 |
| `release-please-config.json` / `.release-please-manifest.json` | 自动版本发布 |
| `.pre-commit-config.yaml` | 本地门禁 G1 |
| `commitlint.config.cjs` | 提交校验 |
| `.gitattributes` | 换行符/二进制/语言统计 |
| `.env.example` | 环境变量占位清单 |
| `LICENSE` | 私有项目放 `UNLICENSED` 说明 |

### 2.5 状态机

```
Issue: Backlog → Ready → In Progress → In Review → Done
                    ↘ Blocked（外部依赖）↗
PR:    Draft → Ready for review → CI 全绿 + G4 通过 → Squash merged → 分支自动删除
```

| 迁移 | 触发条件 | 执行者 |
|---|---|---|
| Backlog → Ready | 有验收标准 + 估时 ≤ 3 天 | AI 可执行 |
| Ready → In Progress | 分支已创建且首次提交完成 | AI 可执行 |
| In Progress → In Review | PR 已开且非 Draft | AI 可执行 |
| In Review → Done | PR 已合并 + Issue 自动关闭 | 自动 |
| 任意 → Blocked | 缺人类决策/外部依赖 | 必须通知人类 |

### 2.6 DoR 与 DoD

**DoR（Issue 进入 Ready 前）**

- [ ] 标题是“动词 + 对象 + 结果”，不含“优化一下”等模糊词
- [ ] 有可勾选的验收标准，每条可被命令或肉眼验证
- [ ] 写明“不做范围”
- [ ] 涉及技术选型时有 ADR 或 `status:needs-decision`
- [ ] 涉及处置、审计、数据主权时已加 `risk:high` 并指定对应规范章节
- [ ] 涉及契约变更时已说明兼容策略

**DoD（Issue 可关闭前）**

- [ ] 主干 CI 全绿，`make verify` 通过
- [ ] 新增/修改逻辑有对应测试，或说明豁免理由
- [ ] 无新增 lint/类型错误
- [ ] CHANGELOG 条目已由工具生成
- [ ] 架构选择已补 ADR
- [ ] 涉及运维变更已更新 `docs/runbook.md`
- [ ] 涉及契约变更已通过兼容性检查
- [ ] 涉及租户/区域隔离、L3 脱敏、审计点已补充用例
- [ ] 涉及处置/安全/数据主权已通过额外评审并留记录

### 2.7 仓库结构与格式

#### 2.7.1 顶层布局（唯一合法布局）

```
/
├─ frontend/                 # React 门户
├─ control-plane/            # Java 控制面
├─ data-plane/               # Go 数据面
├─ algorithm/                # Python 算法
├─ contracts/                # OpenAPI / Proto / Event Schema
├─ deploy/
│  ├─ helm/                  # center/region charts
│  └─ argocd/                # GitOps 应用
├─ infra/terraform/          # 基础设施
├─ tests/
│  ├─ e2e/ perf/ chaos/ security/
├─ docs/
│  ├─ adr/ design/ runbook.md metrics.md
├─ 规范/                     # 项目规范（11 份）
├─ scripts/                  # 构建/运维脚本，支持 --help
├─ assets/                   # 脱敏后的图片与样例
├─ .github/
└─ 根级配置文件
```

硬规则：

- 禁止 `utils/`、`common/`、`misc/`、`temp/`、`新建文件夹`、`old/`。
- 模块按业务领域命名；控制面内部按 `api/application/domain/infrastructure` 分层，数据面按领域包组织。
- 跨模块只能通过契约或应用服务交互，禁止直接访问对方数据库。
- 一个文件一个主要导出；单文件 > 400 行或承担两个职责即拆分。
- `contracts/` 是唯一契约源；前端/数据面/算法不得手写重复 DTO。

#### 2.7.2 命名规则

| 对象 | 规则 | 正例 | 反例 |
|---|---|---|---|
| 目录/普通文件 | kebab-case | `device-identity/`、`rate-limit.ts` | `DeviceIdentity/` |
| React 组件 | PascalCase | `DeviceDetail.tsx` | `device-detail.component.tsx` |
| Java 类 | PascalCase | `DeviceIdentityService` | `device_identity_service` |
| Go 文件 | snake_case | `identity_merge.go` | `IdentityMerge.go` |
| Python 模块 | snake_case | `risk_scorer.py` | `RiskScorer.py` |
| 常量 | UPPER_SNAKE | `MAX_RETRY_COUNT` | `maxRetryCount` |
| 禁止 | 空格、中文文件名、`-final`/`-v2` 后缀 | `device-identity` | `设备最终版(2).md` |

#### 2.7.3 `.gitattributes`

```gitattributes
* text=auto eol=lf
*.ps1 text eol=crlf
*.bat text eol=crlf
*.png binary
*.jpg binary
*.pdf binary
*.woff2 binary
*.jar binary
pnpm-lock.yaml linguist-generated=true
```

验收：`git ls-files --eol | rg -v 'i/lf|i/crlf|i/none|i/-text'` 无输出。

#### 2.7.4 `.gitignore` 基线

```gitignore
# Node
node_modules/
dist/
coverage/
.pnpm-store/

# Java
target/
*.class
.mvn/wrapper/maven-wrapper.jar

# Go
bin/
*.test
coverage.out

# Python
__pycache__/
.venv/
.pytest_cache/
.ruff_cache/

# 通用
.env
.env.*
!.env.example
*.log
*.pem
*.key
*.p12
.DS_Store
Thumbs.db
.idea/
.vscode/*
!.vscode/extensions.json

# 部署与数据
*.tfstate
*.tfstate.*
kubeconfig*
*.sqlite
*.dump
```

验收：`git ls-files | rg '(^|/)(node_modules|target|dist|\.env$)'` 无输出。

#### 2.7.5 大文件与二进制

- 单文件 > 5 MB 不入库；构建产物走 Release assets，数据走对象存储。
- 禁止提交数据集、模型权重、视频、安装包、数据库快照、生产日志。
- 必须版本化的二进制用 Git LFS；禁止 submodule。
- 检查大对象：

```bash
git rev-list --objects --all \
  | git cat-file --batch-check='%(objecttype) %(objectname) %(objectsize) %(rest)' \
  | awk '$1=="blob" && $3>5242880 {print $3, $4}' | sort -rn | head -20
```

#### 2.7.6 README 首屏（固定 6 段）

1. 一句话定位（做什么、给谁用）
2. 状态与要求（运行环境、版本）
3. 快速开始（≤ 3 条命令）
4. 目录地图（指向 `docs/`、`规范/`、各模块）
5. 配置项表（键名、含义、默认值，全部占位）
6. 许可证与联系方式

#### 2.7.7 仓库卫生

| 项 | 规则 | 验收命令 |
|---|---|---|
| 分支数 | 仅 `main` + ≤ 3 个活跃分支 | `git ls-remote --heads origin \| wc -l` |
| 构建产物 | 不提交 `target/`、`dist/`、`coverage/` | 同 2.7.4 |
| 体积 | 仓库 < 1 GB | `du -sh .git` |
| 远端清理 | 合并后删远端分支 | `git push origin --delete <branch>` |

### 2.8 脱敏规范

> **脱敏与仓库可见性无关**：private 只是一道访问控制，不能替代脱敏，也无法约束已被授权成员的转述、截图与下载。无论仓库是 private 还是 public，都按本节 L1–L4 执行；转公开不触发新的脱敏动作，只切换可见范围。

#### 2.8.1 敏感级别

| 级别 | 内容 | 允许位置 |
|---|---|---|
| L1 公开 | 规则模板、标准库、脱敏样例 | 允许 |
| L2 内部 | 内网 IP/FQDN、组织架构、客户名、未公开路线图 | 不入库，文档用占位符 |
| L3 敏感 | 真实 MAC、IP、主机名、`device_id`、账号、资产台账、姓名/手机号/邮箱 | 不入库；测试用文档保留地址与虚构值 |
| L4 高敏 | 原始报文、认证凭据、生产日志、数据库快照 | 任何仓库都不行 |

> 分级口径与《系统设计方案》4.4.3 一致。token、AK/SK、私钥、数据库密码、签名密钥是 L4“认证凭据”的子集，本文件单列为“凭证”，以便密钥扫描门禁直接表达。

判定口径：只要不是“公网上任何人看到都无所谓”，就按敏感处理。

#### 2.8.2 测试数据占位

- IPv4 使用 RFC 5737 文档地址：`192.0.2.0/24`、`198.51.100.0/24`、`203.0.113.0/24`。
- IPv6 使用 `2001:db8::/32`。
- MAC 使用文档保留段：`00:00:5E:00:53:00` 至 `00:00:5E:00:53:FF`。
- 租户使用 `tenant-a`、`tenant-b`；设备使用 `device-0001`；区域使用 `region-test-1`。
- 截图必须清除真实地址栏、账号、通知、终端历史；图片入库前剥离 EXIF：

```bash
exiftool -all= assets/screenshot.png
```

#### 2.8.3 配置与密钥

- 配置经环境变量注入；代码只读环境变量。
- `.env.example` 只写键名与明显假值：

```dotenv
DATABASE_URL=postgres://app:password@localhost:5432/app
KAFKA_BOOTSTRAP=localhost:9092
API_BASE_URL=http://localhost:8080
VAULT_ADDR=https://vault.example.com
```

- `.env*`（除 `.env.example`）、`*.pem`、`*.p12`、`credentials.json` 必须在 `.gitignore`。
- CI 通过 `${{ secrets.NAME }}` 注入；禁止 `echo` 输出。
- 前端不得包含任何长期凭证；打包后等同公开。
- 生产 Kubeconfig、Vault Token、区域密钥不得进入仓库或 CI 日志。

#### 2.8.4 日志与异常

- 禁止打印 `Authorization`、`Cookie`、请求/响应全文、SQL 参数原值、设备命令明文。
- L3 字段必须脱敏：MAC 保留 OUI，IP 保留前两段，主机名只留首尾。
- 统一 redact 键集合：
  `password, passwd, token, secret, authorization, cookie, apiKey, mac, ip, hostname, device_id, tenant_id`
  其中 `tenant_id` 可按哈希保留关联能力，但不得与外部可识别信息组合。
- 生产日志保留期按系统设计执行；不得把生产日志下载到本地或提交仓库。
- 异常栈不得携带请求上下文中的 L3/L4 数据。

#### 2.8.5 文档与素材

- 示例统一占位符：`${API_KEY}`、`<tenant-a>`、`device-0001`、`vX.Y.Z`、`<issue号>`。
- 架构图主机名用逻辑名（`control-api`、`region-ingest`），不写真实 FQDN/IP。
- 截图前清除地址栏、账号头像、通知、终端历史、书签栏。
- 分享链接禁止携带凭证：`?access_token=`、`?X-Amz-Signature=`、`?sig=`。
- PR/Issue 中粘贴日志、配置、截图同样按本节脱敏。

#### 2.8.6 三道检测

| 层级 | 手段 | 命令 |
|---|---|---|
| 本地 G1 | gitleaks pre-commit | `pre-commit run gitleaks --all-files` |
| CI | 每 PR 跑 gitleaks | `gitleaks detect --source . --redact -v` |
| 远端 | GitHub secret scanning + push protection | P0.5 开启 |

补充检查（只提示，不进 CI 门禁）：

```bash
rg -n --hidden -g '!.git' 'AKIA[0-9A-Z]{16}|ghp_[A-Za-z0-9]{36}|sk-[A-Za-z0-9]{20,}|-----BEGIN (RSA|OPENSSH|EC) PRIVATE KEY-----'
rg -n --hidden -g '!.git' '\b(10|192\.168|172\.(1[6-9]|2[0-9]|3[01]))\.[0-9]{1,3}\.[0-9]{1,3}\b'
rg -n --hidden -g '!.git' '\b1[3-9][0-9]{9}\b'
```

#### 2.8.7 泄露处置 SOP（顺序不可交换）

1. **立即轮换**：吊销 key、改密码、重发 token；先止血。
2. **清除暴露面**：删除文件/评论/Release 附件；必要时先转 private（仅临时止血，不能替代轮换与历史清理）。
3. **清理历史**：单人仓库可用 `git filter-repo` 删除文件或替换内容。
4. **复盘**：把泄露模式写成 gitleaks 自定义规则，避免复发。

历史重写不等于安全：已推送内容视为已泄露，第 1 步轮换不可省略。

#### 2.8.8 脱敏检查清单

- [ ] `gitleaks detect --source . --redact -v` 无凭证命中
- [ ] `.env*` 未被追踪，`.env.example` 只有占位值
- [ ] 无真实 MAC/IP/主机名/`device_id`
- [ ] 无真实姓名/手机号/邮箱/身份证
- [ ] 无内网 IP、FQDN、内部系统链接
- [ ] 日志与异常路径不含 L3/L4
- [ ] 文档、注释、示例中的密钥均为占位符
- [ ] 截图/图片已脱敏并剥离 EXIF
- [ ] PR/Issue 内容已脱敏
- [ ] 已全仓库搜索组织名、客户名、路线图关键词（任何可见性均执行，不限于转公开前）

---

## 3. 初始化（P0，只做一次）

> 顺序不可颠倒。每一步结束跑验收，FAIL 则修复后重跑本步。

### P0.1 创建或接管仓库

```bash
# 新建
gh repo create ${OWNER}/${REPO} --public --description "终端合规治理平台：多区域终端合规检测、处置与审计"
git clone git@github.com:${OWNER}/${REPO}.git && cd ${REPO}
git checkout -b ${BASE} 2>/dev/null || true

# 接管已有仓库
git remote -v
gh repo view ${OWNER}/${REPO} --json defaultBranchRef --jq .defaultBranchRef.name
```

验收：`git remote -v` 含目标仓库；默认分支为 `main`。
失败处理：`gh repo edit ${OWNER}/${REPO} --default-branch main`。

### P0.2 落地目录骨架

按 2.4 与 2.7.1 创建目录和根级文件，提交：

```bash
git add -A && git commit -m "chore: 初始化多语言 monorepo 与流程配置"
git push -u origin ${BASE}
```

验收：GitHub 上能看到 `frontend/`、`control-plane/`、`data-plane/`、`algorithm/`、`contracts/`、`deploy/`、`docs/`、`规范/`。

### P0.3 初始化标签

```bash
while IFS='|' read -r n c d; do
  gh label create "$n" --color "$c" --description "$d" --force
done < .github/labels.txt
```

验收：`gh label list --limit 100 --json name --jq 'length'` ≥ 19，且含 `area:data`、`risk:high`。

### P0.4 开启基础分支保护

先只防误操作，不配 required checks（CI 还没跑过）：

```bash
gh api -X PUT repos/${OWNER}/${REPO}/branches/${BASE}/protection \
  --input protection-basic.json
```

验收：

```bash
gh api repos/${OWNER}/${REPO}/branches/${BASE}/protection \
  --jq '{force: .allow_force_pushes.enabled, del: .allow_deletions.enabled, admins: .enforce_admins.enabled}'
```

期望：`force=false`、`del=false`、`admins=true`。

### P0.5 开启安全能力

```bash
gh api -X PATCH repos/${OWNER}/${REPO} --input security.json
gh api -X PUT repos/${OWNER}/${REPO}/vulnerability-alerts
gh api -X PUT repos/${OWNER}/${REPO}/automated-security-fixes
```

`security.json`：

```json
{
  "security_and_analysis": {
    "secret_scanning": { "status": "enabled" },
    "secret_scanning_push_protection": { "status": "enabled" }
  }
}
```

验收：两项均为 `enabled`。私有库无 GHAS 时降级为本地 gitleaks，并在 `CONTRIBUTING.md` 记录。

### P0.6 接入多语言 CI 并首次运行

落盘 9.1 的 `ci.yml`，确保仓库根有可执行的 `Makefile`，至少包含：

```makefile
verify: fmt lint test
fmt:
	@echo "run language formatters"
lint:
	@echo "run language linters"
test:
	@echo "run unit and integration tests"
contract-check:
	@echo "validate OpenAPI/Proto/Event schemas"
smoke:
	@echo "run center + canary region smoke journey"
```

控制面 wrapper 已入库（`control-plane/mvnw`、`mvnw.cmd`、`.mvn/wrapper/maven-wrapper.properties`，Maven 3.9.11，only-script 无 jar）；需要重新生成时使用固定插件版本（系统 Maven 3.8.7 与 wrapper 插件 3.4.0 不兼容）：

```bash
cd control-plane && mvn -N org.apache.maven.plugins:maven-wrapper-plugin:3.3.2:wrapper -Dmaven=3.9.11 -Dtype=only-script && cd ..
```

推送后验证：

```bash
git commit --allow-empty -m "ci: 验证多语言流水线"
git push
gh run list --workflow=ci.yml --limit 1
```

验收：`gh run view <run-id>` 为 `success`，`verify` 与 `secret-scan` 均通过。

### P0.7 升级完整分支保护（需人类确认）

```bash
gh api repos/${OWNER}/${REPO}/commits/${BASE}/check-runs --jq '.check_runs[].name'
```

把真实检查名填入 `protection.json` 的 `contexts`，通常为 `verify`、`secret-scan`。然后：

```bash
gh api -X PUT repos/${OWNER}/${REPO}/branches/${BASE}/protection \
  --input protection.json
```

验收：`force=false`、`admins=true`、`checks` 含实际 job 名。
失败处理：`Invalid check context` 时重新取检查名；403 时 `gh auth refresh -s repo`。

### P0.8 接入自动发布

落盘 9.3 `release.yml`、9.4 `release-please-config.json` 与 `.release-please-manifest.json`（`{".": "0.1.0"}`），通过 PR 合并。

发布产物必须包含：

- 平台版本 tag `vX.Y.Z` 与 CHANGELOG；
- 前端静态包；
- 控制面、数据面、算法镜像（digest 固定）；
- Helm Chart 包；
- SBOM 与镜像签名。

验收：`gh workflow list` 含 `release`；首次发布产出完整物料。

### P0.9 创建 Projects 看板

```bash
gh project create --owner ${OWNER} --title "${REPO} 路线图" --format json
```

网页端补充 Status：Backlog / This Week / In Progress / In Review / Done；配置 Auto-add：`is:issue,pr is:open`。

验收：新建 Issue 后 30 秒内自动出现。

### P0.10 记录项目配置

在 `CONTRIBUTING.md` 顶部写入 0.4 的 9 项答案、L3 判定、启用的门禁与 `make` 命令。
验收：人类仅凭该段即可复现流程。

### P0.11 账号安全与备份

| 项 | 要求 |
|---|---|
| 登录 | 2FA 或 Passkey；恢复码离线保存 |
| 令牌 | OAuth 优先；PAT 仅 `repo/workflow/project`，90 天轮换 |
| SSH | 专用 ed25519 密钥 + passphrase |
| 部署密钥 | 只读 deploy key，不复用个人密钥 |
| 仓库备份 | 每周 `git clone --mirror` 到异地，保留 4 周 |
| Secrets | 密码管理器只存键名与获取方式，不存明文 |
| 设备丢失 | 撤销 Session → 轮换 PAT/SSH → 查 audit log |

> GitHub 不是备份。仓库误删、账号被封、历史误改，唯一能救你的是镜像副本。

---

## 4. 日常执行（P1–P8）

### 4.1 P1 创建 Issue（唯一入口）

任何预计 > 30 分钟的工作都必须先建 Issue：

```bash
gh issue create \
  --title "feat: 支持设备身份冲突人工合并" \
  --label "type:feature,area:data,p:1" \
  --body-file /tmp/issue-body.md
```

Issue 必须包含：目标、验收标准（checkbox）、不做范围；涉及高风险时加 `risk:high`。AI 创建追加 `source:ai`。

验收：标签与标题合规；看板 Status 为 `Backlog`。无验收标准不得进入 Ready。

### 4.2 P2 开分支

```bash
git checkout ${BASE} && git pull --ff-only
git checkout -b feat/<issue号>-<短横线描述>
```

验收：`git branch --show-current` 匹配 2.1 正则。

### 4.3 P3 开发与提交

```bash
make fmt
make lint
make test
pre-commit run --all-files
git add -A
git commit -m "feat(data): 支持身份冲突人工合并"
```

规则：

- bug 修复先写失败测试再写实现。
- 每个提交保持可编译；不确定时用 `git stash`，不要提交半成品。
- 涉及契约变更先改 `contracts/`，再生成/更新各端代码。
- 涉及处置/审计/数据主权，先读对应规范并在 Issue 留检查记录。

验收：`make verify` 退出码 0；提交信息符合 2.2 正则。

### 4.4 P4 开 PR（单人也要开）

```bash
cp .github/pull_request_template.md "${TMPDIR:-/tmp}/pr-body.md"
git push -u origin HEAD
gh pr create \
  --title "feat(data): 支持身份冲突人工合并" \
  --base ${BASE} \
  --body-file "${TMPDIR:-/tmp}/pr-body.md"
```

PR 标题即未来的 Squash 提交标题，必须合规。草稿用 `--draft`，准备好后 `gh pr ready <n>`。

验收：`gh pr checks` 全绿；`mergeable=MERGEABLE`。

### 4.5 P5 自我评审（L3 强制）

1. **冷却期**：PR 创建后至少 10 分钟再复查 diff。
2. **AI 二次审查**：触发一次独立 review，只采纳能复现的问题。
3. **逐条过 G4 清单**，并在 PR 评论记录结论。
4. **高风险变更**：`risk:high` 必须额外检查租户/区域隔离、L3 脱敏、审计点、回滚方案；如有人类评审资源，必须第二人复核。

```bash
gh pr diff <n> --patch | less
gh pr checks <n> --watch
```

### 4.6 P6 合并与收尾

```bash
gh pr merge <n> --squash --delete-branch
```

验收：PR `MERGED`；Issue `CLOSED`；release-please 已更新 Release PR。

### 4.7 P7 发布与回滚

**常规发布**

1. 确认 Release PR 的版本号、CHANGELOG 与镜像 digest。
2. CI 全绿后合并 Release PR。
3. 发布中心控制面 → 金丝雀区域 → 其余区域。
4. 金丝雀按 5% → 25% → 100% 扩面，观察错误率、处置成功率、对账延迟。
5. 发布后至少观察 30 分钟或一个完整对账周期。

```bash
gh release list --limit 3
gh release view <tag> --json tagName,body
```

**回滚（优先于修复）**

```bash
# 应用回滚
helm rollback <release> <revision> -n <namespace>

# 代码回滚
git revert --no-edit <bad-commit-sha>
git push origin ${BASE}
```

- 数据迁移只回代码，不自动回滚数据；数据修复走单独脚本。
- 回滚后记录：影响范围、开始/恢复时间、根因、后续 Issue。
- 热修不得直改主干，走 `fix/<issue>-hotfix-<描述>`，合并后立即打 patch。

### 4.8 P8 Git 异常处理

| 场景 | 处理 | 命令 |
|---|---|---|
| main 已前进，分支冲突 | 变基并逐个解决 | `git fetch && git rebase origin/main` |
| 变基乱了 | 中止 | `git rebase --abort` |
| 提交信息写错（未推送） | 修补 | `git commit --amend` |
| 提交信息写错（自己分支已推送） | 安全强推 | `git push --force-with-lease` |
| 漏文件 | 追加到上次提交 | `git add <file> && git commit --amend --no-edit` |
| squash 后继续开发 | 换新分支 | `git switch -c feat/<新issue>-xxx origin/main` |
| 误删本地分支 | reflog 找回 | `git reflog` → `git branch <name> <sha>` |
| 误 reset | reflog 恢复 | `git reflog` → `git reset --hard <sha>` |
| 误提交敏感文件（未推送） | 撤销并移出索引 | `git reset HEAD~1 && git restore --staged <file>` |
| 误提交敏感文件（已推送） | 走 2.8.7 SOP | 先轮换凭证，再清历史 |
| 搬到另一分支 | cherry-pick | `git cherry-pick <sha>` |

**签名提交**：

```bash
git config --global gpg.format ssh
git config --global user.signingkey ~/.ssh/id_ed25519.pub
git config --global commit.gpgsign true
```

禁止：`git push --force`（只用 `--force-with-lease`）；在已合并分支继续提交；用 `git reset --hard` 处理已推送历史。

---

## 5. 质量门禁（G1–G6）

| Gate | 触发点 | 命令 | 通过阈值 | 失败动作 |
|---|---|---|---|---|
| G1 本地提交 | `git commit` | `make verify` + `pre-commit run --all-files` | 退出码 0，无密钥告警 | 阻止提交 |
| G2 集成测试 | PR CI | `gh pr checks` | `verify` 全绿 | 修到绿，禁止 `--admin` |
| G3 静态与安全 | PR CI | lint、类型、CodeQL、gitleaks | 0 error，无凭证 | 修到绿 |
| G4 人工清单 | 合并前 | 见下 | 全部通过 | 退回 In Progress |
| G5 发布冒烟 | 发布前 | `make smoke` | 中心 + 金丝雀区域核心旅程通过 | 不发布 |
| G6 线上观察 | 发布后 | 看告警/错误率/对账 | 无新增 P0/P1，指标正常 | 立即回滚 |

**G4 自查清单（L3，逐条在 PR 评论确认）**

1. 无调试代码、临时开关、注释逻辑、`console.log`/`fmt.Println`/`print`。
2. 无未声明依赖；lockfile 与依赖清单一致。
3. 新增逻辑有测试，或说明豁免理由。
4. 破坏性变更（API/DB/事件/配置）已标注并有迁移方案。
5. 涉及部署/配置/定时任务的改动已更新 `docs/runbook.md`。
6. 无凭证、无 L2 内部地址、无 L3 终端标识、无 L4 原始数据；L1 公开内容可入库。
7. 多租户/区域隔离有用例；L3 字段默认脱敏；写操作有审计事件。
8. 处置/规则/执行器变更验证了幂等、回读与 Saga 回滚；高风险变更已做额外评审。

---

## 6. 周期任务（R1–R4）

### R1 每周一（30 分钟）

- 从 Backlog 选 3–5 个 Issue 到 `This Week`，设定可交付周目标。
- 关闭过期/重复 Issue；检查超过 14 天的开放 PR。
- 确认本周是否有处置/安全/数据主权变更，提前安排评审。

```bash
gh issue list --state open --limit 100 --json number,title,labels
gh pr list --state open
```

### R2 每两周（30 分钟）

- 复盘完成率、延期原因（估错/打断/需求变更/环境故障）。
- `type:tech-debt` 开放 Issue > 5 时，下个迭代预留 20% 容量。
- 只落地 1 条流程改进，写入 `CONTRIBUTING.md`。

### R3 每月（1 小时）

- [ ] 合并 Dependabot minor/patch；大版本单独评估并需人类确认。
- [ ] 检查 CI 耗时；单次 > 15 分钟则拆分或加缓存。
- [ ] 重跑 P0.7 验收，确认分支保护未被静默关闭。
- [ ] `git remote prune origin`，清扫 30 天未动分支。
- [ ] 更新 ADR 索引，裁决 `status:needs-decision`。
- [ ] 在 staging 空跑回滚，记录耗时与卡点。
- [ ] 从 mirror 副本恢复并跑通 `make verify`。
- [ ] 检查证书、API Key、DEK 轮换计划。
- [ ] 检查 Kafka 积压、数据库复制、备份与对账差异。
- [ ] 审查 CI/Actions 用量与镜像仓库配额。

### R4 每月度量（写入 `docs/metrics.md`）

| 指标 | 计算方式 | 健康线 |
|---|---|---|
| 部署频率 | 每月平台 Release 数 | ≥ 4 |
| 变更前置时间 | Issue 创建到合并的中位数 | ≤ 3 天 |
| 变更失败率 | revert 次数 / 发布次数 | < 15% |
| 恢复时长 | 故障发现到回滚完成 | < 30 分钟 |
| CI 时长 | 单次 PR 全流程 P50 | < 15 分钟 |
| 需求追踪覆盖率 | 有测试用例的 FR / 全部 FR | 100% |

连续两月任一指标劣化，在 R2 定一条改进并落地。

---

## 7. 文档规则（D1–D5）

### D1 ADR

触发三问任一为“是”就写：会影响多个模块吗？有被否决的备选方案吗？半年后自己会问“为什么这么选”吗？

命名：`docs/adr/NNNN-kebab-case.md`；必须含背景、候选方案、决定、后果四段。

### D2 设计方案

跨模块、新增外部依赖、数据迁移、契约变更前，先写 `docs/design/<issue号>-<主题>.md`，PR 中引用。

### D3 运维管理手册（Runbook）

`docs/runbook.md`（`TCGP-RB-001`）是《系统运维管理手册》，必须含：目的与范围、规范性引用、术语与缩略语、部署步骤、回滚步骤、健康检查、常见故障、区域断网处置、证书/密钥轮换、急停开关、运维管理流程（变更/Go-No-Go、备份恢复、巡检、事件、培训演练）、告警 Runbook 索引（`RB-<域>-<序号>`，字段对齐 STD-OPS-001 附录 A）与检查清单。评审、培训与演练记录留存在手册附录；生产环境演练归 M6。

### D4 十一份项目规范

> 编号、路径、适用场景与组合阅读顺序速查见 `规范/规范索引.md`。

以下文档是强制基线，改动需走 PR：

- `规范/前端设计最佳实践规范.md`（STD-FE-001）
- `规范/后端代码编写最佳实践规范.md`（STD-BE-001）
- `规范/系统测试最佳实践规范.md`（STD-QA-001）
- `规范/项目文档编写管理最佳实践规范.md`（STD-DOC-001）
- `规范/项目部署运维最佳实践规范.md`（STD-OPS-001）
- `规范/接口与事件契约最佳实践规范.md`（STD-API-001）
- `规范/数据安全与数据治理最佳实践规范.md`（STD-DATA-001）
- `规范/规则DSL与规则运营最佳实践规范.md`（STD-RULE-001）
- `规范/设备适配与处置执行最佳实践规范.md`（STD-ENF-001）
- `规范/算法与模型治理最佳实践规范.md`（STD-AI-001）
- `规范/数据库设计与迁移最佳实践规范.md`（STD-DB-001）

### D5 用户手册

`docs/user-manual.md`（`TCGP-UM-001`）是《系统用户使用手册》，面向最终用户、业务支持与管理员，必须含：目的与范围、规范性引用、术语与缩略语、系统概述与访问、角色与权限、核心业务操作指引（按任务组织并覆盖门户全部页面、真实按钮/字段名与预期结果）、常见问题 FAQ、安全与合规使用须知、附录（页面路由索引、权限矩阵、截图索引）与检查清单。页面、功能或权限变化须在同一 PR 同步更新；不得写入运维内部命令、真实凭证或 L3 明文数据，运维操作链接至 `docs/runbook.md`；界面截图须使用脱敏/演示数据并登记到 `assets/screenshots/README.md` 与手册附录。

设计文档 `docs/design/system-design.md` 是需求与架构基线；变更必须更新版本与修订记录。

---

## 8. AI 协作规范

### 8.1 决策规则

| 场景 | 默认动作 | 需人类确认 |
|---|---|---|
| 要求改代码但无 Issue | 先建 Issue 再开分支 | 否 |
| 要求直接 push main | 拒绝，改走 PR | 否 |
| CI 失败但催进度 | 停下修 CI | 否 |
| 测试失败原因不明 | 保留现场，开 `type:bug` | 否 |
| 技术选型 | 给 2–3 个方案 + 权衡，标 `status:needs-decision` | 是 |
| 改分支保护/Secrets/删除数据 | 先输出命令，等待确认 | 是 |
| 需求与 ADR 冲突 | 先写 ADR 草案 | 是 |
| 不确定是否超范围 | 按超范围处理并询问 | 是 |
| 依赖 patch/minor | 走 PR，CI 绿即合并 | 否 |
| 依赖 major | 开 Issue + 评估 | 是 |
| 发现安全问题 | 不写公开 Issue，私信人类 | 是 |
| 要求跳过门禁 | 拒绝并说明风险 | — |

### 8.2 规则文件

仓库根放 `AGENTS.md`；Copilot 另加 `.github/copilot-instructions.md`。只写行为约束，不写项目介绍。

```markdown
# AGENTS.md

## 必做
- 改动前确认 Issue；无 Issue 先创建并打 source:ai
- 分支/提交遵循 playbook 2.1 / 2.2
- 提交前运行 make verify
- 涉及处置/审计/数据主权/契约时，先读对应规范并列出检查项
- 完成后回传：改动文件、验证命令、原始结果

## 禁改（需人类确认）
- .github/workflows/**
- 分支保护、Secrets、Release 与生产部署配置
- contracts/** 的破坏性变更
- control-plane/**/enforcement/**、data-plane/**/enforce/**
- deploy/prod/**、infra/prod/**
- 已发布迁移脚本（`control-plane/src/main/resources/db/migration/`、`data-plane/migrations/`，只允许新增）

## 行为约束
- 单次改动 ≤ 10 个文件、≤ 400 行；超出先拆 Issue
- 不做与 Issue 无关的重构、格式化、重命名
- 不伪造测试结果、审计记录或运行输出
- 技术选型不确定时给 2–3 个方案，标 status:needs-decision
```

### 8.3 可改边界

| 路径 | 默认权限 | 条件 |
|---|---|---|
| `frontend/` `control-plane/` `data-plane/` `algorithm/` `tests/` `docs/` | 可改 | 通过 G1–G4 |
| `contracts/` | 可改 | 兼容性检查通过；破坏性变更需人类确认 |
| `deploy/` `infra/` | 禁改 | 人类确认后执行；生产变更走审批 |
| `.github/workflows/` | 禁改 | 人类确认 |
| 迁移脚本 | 只增 | 已发布脚本永不修改 |
| 依赖清单 | 可加 | PR 说明理由、体积、替代方案 |
| `LICENSE` `SECURITY.md` 分支保护 | 禁改 | 仅人类操作 |

### 8.4 上下文注入

每次新会话按顺序注入：

1. `AGENTS.md`
2. `CONTRIBUTING.md`
3. 目标 Issue 全文
4. 该 Issue 圈定的 3–10 个相关文件
5. 相关规范章节与最近 3 条提交

会话纪律：一个会话只处理一个 Issue；结束把变更摘要、验证结果、未决问题写回 Issue。

### 8.5 产出标注与审查

- AI 参与提交在 body 加 `Assisted-by: <tool-name>`；禁止伪造人类 `Co-authored-by`。
- PR 描述标注 AI 生成或改写的文件。
- 逐行读 diff；确认符号/API 真实存在；测试必须真实失败过；命令先在本地跑通再写入文档。

---

## 9. 模板附录

### 9.1 `.github/workflows/ci.yml`

```yaml
name: ci
on:
  pull_request:
  push:
    branches: [main]

concurrency:
  group: ci-${{ github.ref }}
  cancel-in-progress: true

permissions:
  contents: read

jobs:
  verify:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - uses: dorny/paths-filter@v3
        id: filter
        with:
          filters: |
            frontend:
              - 'frontend/**'
              - 'contracts/**'
              - '.github/workflows/ci.yml'
            control:
              - 'control-plane/**'
              - 'contracts/**'
            data:
              - 'data-plane/**'
              - 'contracts/**'
            algo:
              - 'algorithm/**'
            contracts:
              - 'contracts/**'
            deploy:
              - 'deploy/**'
              - 'infra/**'

      - if: steps.filter.outputs.frontend == 'true'
        uses: pnpm/action-setup@v4
        with:
          version: 9
      - if: steps.filter.outputs.frontend == 'true'
        uses: actions/setup-node@v4
        with:
          node-version: 20
          cache: pnpm
          cache-dependency-path: frontend/pnpm-lock.yaml
      - if: steps.filter.outputs.frontend == 'true'
        working-directory: frontend
        run: |
          pnpm install --frozen-lockfile
          pnpm lint
          pnpm typecheck
          pnpm test -- --run
          pnpm build

      - if: steps.filter.outputs.control == 'true'
        uses: actions/setup-java@v4
        with:
          distribution: temurin
          java-version: '17'
          cache: maven
      - if: steps.filter.outputs.control == 'true'
        working-directory: control-plane
        run: ./mvnw -B verify

      - if: steps.filter.outputs.data == 'true'
        uses: actions/setup-go@v5
        with:
          go-version: '1.26'
          cache-dependency-path: data-plane/go.sum
      - if: steps.filter.outputs.data == 'true'
        working-directory: data-plane
        run: |
          go vet ./...
          go test -race ./...
          go build ./...

      - if: steps.filter.outputs.algo == 'true'
        uses: actions/setup-python@v5
        with:
          python-version: '3.11'
      - if: steps.filter.outputs.algo == 'true'
        working-directory: algorithm
        run: |
          pip install uv
          uv sync --frozen
          uv run ruff check .
          uv run pytest

      - if: steps.filter.outputs.contracts == 'true'
        run: make contract-check

      - if: steps.filter.outputs.deploy == 'true'
        run: helm lint deploy/helm/*

  secret-scan:
    runs-on: ubuntu-latest
    permissions:
      contents: read
      pull-requests: write
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
      - uses: gitleaks/gitleaks-action@v2
        env:
          GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}
```

> 需要的检查名是 `verify` 与 `secret-scan`。不要用 `paths-ignore` 跳过整个 workflow，否则 required check 会永久等待。

### 9.2 `.github/workflows/codeql.yml`

```yaml
name: codeql
on:
  push:
    branches: [main]
  pull_request:
    branches: [main]
  schedule:
    - cron: '0 3 * * 1'

permissions:
  security-events: write
  contents: read

jobs:
  analyze:
    runs-on: ubuntu-latest
    strategy:
      matrix:
        language: [java, go, javascript-typescript, python]
    steps:
      - uses: actions/checkout@v4
      - uses: github/codeql-action/init@v3
        with:
          languages: ${{ matrix.language }}
      - uses: github/codeql-action/analyze@v3
```

### 9.3 `.github/workflows/release.yml`

```yaml
name: release
on:
  push:
    branches: [main]
  release:
    types: [published]
  workflow_dispatch:
    inputs:
      tag:
        description: "要发布的 Release tag"
        required: true
        type: string

permissions:
  contents: write
  pull-requests: write

jobs:
  release-please:
    if: github.event_name == 'push'
    runs-on: ubuntu-latest
    outputs:
      release_created: ${{ steps.release.outputs.release_created }}
      tag_name: ${{ steps.release.outputs.tag_name }}
    steps:
      - id: release
        uses: googleapis/release-please-action@v5
        with:
          config-file: release-please-config.json
          manifest-file: .release-please-manifest.json
```

实际 `.github/workflows/release.yml` 在 release-please 创建 Release 的同一 push 运行中，通过 `release-meta` 作业调用 `scripts/release/resolve-release-tag.sh` 解析 `release_created`/`tag_name`，再进入绑定 `environment: prod` 的 `approval` 人工审批，随后发布镜像、前端包、Helm Chart 与 SBOM。这样不再依赖被 `GITHUB_TOKEN` 抑制的 `release` 事件，也不会漏发制品。保留 `release` 事件与 `workflow_dispatch` 作为补发/重放入口，均必须经过 `prod` 审批；空 tag 与非法 tag 会在发布前失败：

```bash
gh workflow run release.yml --ref main -f tag=v0.2.2
```

### 9.4 `release-please-config.json` + `.release-please-manifest.json`

```json
{
  "$schema": "https://raw.githubusercontent.com/googleapis/release-please/main/schemas/config.json",
  "release-type": "simple",
  "packages": {
    ".": {
      "extra-files": [
        { "type": "generic", "path": "deploy/helm/tcgp/Chart.yaml" }
      ]
    }
  },
  "changelog-sections": [
    { "type": "feat", "section": "新功能" },
    { "type": "fix", "section": "修复" },
    { "type": "perf", "section": "性能" },
    { "type": "revert", "section": "回滚" },
    { "type": "refactor", "section": "重构" },
    { "type": "docs", "section": "文档", "hidden": true },
    { "type": "chore", "section": "杂务", "hidden": true },
    { "type": "ci", "section": "CI", "hidden": true }
  ]
}
```

`deploy/helm/tcgp/Chart.yaml` 的 `version` 与 `appVersion` 行需保留 `# x-release-please-version` 标记，发布 PR 会同步更新。

```json
{ ".": "0.1.0" }
```

### 9.5 `.github/dependabot.yml`

```yaml
version: 2
updates:
  - package-ecosystem: npm
    directory: /frontend
    schedule:
      interval: weekly
    groups:
      minor-and-patch:
        patterns: ["*"]
        update-types: ["minor", "patch"]

  - package-ecosystem: maven
    directory: /control-plane
    schedule:
      interval: weekly

  - package-ecosystem: gomod
    directory: /data-plane
    schedule:
      interval: weekly

  - package-ecosystem: pip
    directory: /algorithm
    schedule:
      interval: weekly

  - package-ecosystem: github-actions
    directory: /
    schedule:
      interval: monthly

  - package-ecosystem: docker
    directory: /deploy
    schedule:
      interval: weekly
```

### 9.6 `.pre-commit-config.yaml`

```yaml
default_install_hook_types: [pre-commit, commit-msg]
repos:
  - repo: https://github.com/pre-commit/pre-commit-hooks
    rev: v4.6.0
    hooks:
      - id: trailing-whitespace
      - id: end-of-file-fixer
      - id: check-yaml
      - id: check-json
      - id: check-merge-conflict
      - id: check-added-large-files
        args: [--maxkb=5120]
      - id: no-commit-to-branch
        args: [--branch, main]

  - repo: https://github.com/gitleaks/gitleaks
    rev: v8.18.4
    hooks:
      - id: gitleaks

  - repo: local
    hooks:
      - id: commitlint
        name: commitlint
        entry: npx --no -- commitlint --edit
        language: system
        stages: [commit-msg]
```

安装：

```bash
pip install pre-commit
pre-commit install --install-hooks
npm i -D @commitlint/cli @commitlint/config-conventional
```

### 9.7 `commitlint.config.cjs`

```js
module.exports = {
  extends: ['@commitlint/config-conventional'],
  rules: {
    'header-max-length': [2, 'always', 72],
    'subject-max-length': [2, 'always', 60],
    'subject-empty': [2, 'never'],
    'subject-case': [0],
    'type-enum': [2, 'always', [
      'feat', 'fix', 'docs', 'style', 'refactor',
      'perf', 'test', 'build', 'ci', 'chore', 'revert',
    ]],
  },
};
```

### 9.8 `.github/labels.txt`

```
type:feature|1D76DB|新功能
type:bug|D73A4A|缺陷
type:tech-debt|FBCA04|技术债
type:docs|0E8A16|文档
type:chore|C5DEF5|杂务/依赖
area:frontend|5319E7|前端门户
area:control|006B75|控制面
area:data|0E8A16|数据面
area:algo|6F42C1|算法服务
area:contracts|0052CC|接口与事件契约
area:deploy|BFD4F2|部署与基础设施
area:security|B60205|安全、审计、数据主权
p:0|B60205|阻塞，立即处理
p:1|D93F0B|本迭代必须完成
p:2|FBCA04|有空再做
risk:high|8B0000|高风险变更
status:blocked|5319E7|被外部阻塞
status:needs-decision|8B4BC4|需人类决策
source:ai|BFD4F2|AI 助手创建
good-first|7057FF|适合碎片时间
```

### 9.9 `protection-basic.json` 与 `protection.json`

基础版：

```json
{
  "required_status_checks": null,
  "enforce_admins": true,
  "required_pull_request_reviews": null,
  "restrictions": null,
  "allow_force_pushes": false,
  "allow_deletions": false
}
```

完整版（把 `contexts` 换成实际检查名）：

```json
{
  "required_status_checks": {
    "strict": true,
    "contexts": ["verify", "secret-scan"]
  },
  "enforce_admins": true,
  "required_pull_request_reviews": {
    "required_approving_review_count": 0,
    "dismiss_stale_reviews": true
  },
  "restrictions": null,
  "required_linear_history": true,
  "allow_force_pushes": false,
  "allow_deletions": false,
  "required_conversation_resolution": true
}
```

单人项目把 `required_approving_review_count` 设为 `0`；关键变更靠 G4 与人工评审补足。

### 9.10 Issue 模板

`feature.yml`：

```yaml
name: 功能需求
description: 新增能力或行为变更
labels: ["type:feature"]
body:
  - type: input
    id: goal
    attributes:
      label: 目标
      placeholder: 安全运营可按区域查看设备合规趋势
    validations:
      required: true
  - type: textarea
    id: ac
    attributes:
      label: 验收标准
      value: |
        - [ ]
        - [ ]
    validations:
      required: true
  - type: textarea
    id: out
    attributes:
      label: 不做范围
    validations:
      required: true
  - type: textarea
    id: risk
    attributes:
      label: 风险与规范
      description: 是否涉及处置、审计、数据主权、契约变更？引用对应规范章节
```

`bug.yml`：

```yaml
name: 缺陷
description: 行为与预期不符
labels: ["type:bug", "p:1"]
body:
  - type: textarea
    id: expected
    attributes:
      label: 期望行为
    validations:
      required: true
  - type: textarea
    id: actual
    attributes:
      label: 实际行为
    validations:
      required: true
  - type: textarea
    id: repro
    attributes:
      label: 复现步骤
    validations:
      required: true
  - type: input
    id: env
    attributes:
      label: 环境
      placeholder: v1.4.0 / region-test-1 / 设备型号
```

`tech-debt.yml`：

```yaml
name: 技术债
description: 已知妥协，需要后续清理
labels: ["type:tech-debt", "p:2"]
body:
  - type: textarea
    id: where
    attributes:
      label: 位置
      description: 文件路径 + 行号或函数名
    validations:
      required: true
  - type: textarea
    id: why
    attributes:
      label: 为什么先妥协
  - type: textarea
    id: risk
    attributes:
      label: 不处理的后果
  - type: textarea
    id: plan
    attributes:
      label: 清理方案
```

### 9.11 PR 模板

```markdown
Closes #

## 改了什么

## 为什么（链接 Issue / ADR / 规范章节）

## 自测方式
- 命令：
- 手动步骤：

## G4 自查
- [ ] 无调试代码/临时开关/注释逻辑
- [ ] 依赖与 lockfile 一致
- [ ] 新增逻辑有测试，或已说明豁免理由
- [ ] 破坏性变更已标注并附迁移方案
- [ ] 涉及运维变更已更新 docs/runbook.md
- [ ] 无凭证、无 L2–L4 禁止入库的数据
- [ ] 租户/区域隔离、L3 脱敏、审计点已覆盖
- [ ] 处置/规则/执行器变更已验证幂等、回读与回滚

## 影响面与回滚
```

### 9.12 ADR 模板

```markdown
# NNNN 标题（动词短语）

- 状态：草案 / 已采纳 / 已废弃（被 NNNN 取代）
- 日期：YYYY-MM-DD
- 相关：#issue号

## 背景

## 候选方案
| 方案 | 优点 | 缺点 | 结论 |
|---|---|---|---|

## 决定
一句话说明选了什么，以及适用边界。

## 后果
- 正面：
- 负面/代价：
- 后续待办：
```

### 9.13 `CONTRIBUTING.md` 骨架

```markdown
# 开发约定

## 项目配置
- 等级：L3
- 前端：React 19 + TypeScript + Ant Design 6 + Vite 8，pnpm
- 控制面：Java 17 + Spring Boot 4.2.1，Maven（ADR-0018）
- 数据面：Go 1.26
- 算法：Python 3.11，uv
- 仓库形态：monorepo
- 部署产物：中心/区域镜像 + Helm Chart
- 默认分支：main
- 发布节奏：每周平台版本，区域灰度
- 仓库可见性：public

## 常用命令
- 本地校验：`make verify`
- 前端：`pnpm --dir frontend lint && pnpm --dir frontend typecheck && pnpm --dir frontend test -- --run`
- 控制面：`cd control-plane && ./mvnw -B verify`
- 数据面：`go test -race ./...`
- 算法：`uv run pytest`
- 契约：`make contract-check`
- 冒烟：`make smoke`

## 分支与提交
- 分支：`feat|fix|docs|chore|refactor|perf|test|ci/<issue号>-<描述>`
- 提交：Conventional Commits，header ≤ 72 字符（subject ≤ 60）
- 合并：Squash only，合并后删除分支

## 流程入口
见 `docs/playbook.md`（P0–P8）。
```

---

## 10. 数据与迁移

### 10.1 唯一原则：向前兼容，分次发布

任何发布必须满足“旧代码 + 新库表”和“新代码 + 旧库表”都能跑。禁止同一版本既改结构又切读写。

### 10.2 三段式

| 阶段 | 动作 | 可回滚 |
|---|---|---|
| 扩展 | 只加可空列/新表/新索引，旧代码无感知 | 是 |
| 迁移 | 双写 + 回填 + 校验，读仍走旧字段 | 是 |
| 收敛 | 切读 → 观察一个版本 → 删旧结构 | 否，只能靠备份 |

一次破坏性结构变更至少跨 2–3 个发布。

### 10.3 PostgreSQL / Flyway 规范

- 控制面迁移在 `control-plane/src/main/resources/db/migration/`；区域迁移在 `data-plane/migrations/`。
- 脚本序号连续、只增不改；必须提供回滚 SQL（放 `deploy/rollback/`，不进入 Flyway 迁移目录）或标注 `IRREVERSIBLE` 与恢复方式。
- 大表加索引使用在线 DDL 或分批执行；禁止在业务事务内执行 DDL。
- 回填脚本必须幂等、分批、可断点续跑。

### 10.4 Kafka 事件兼容

- 事件 Schema 注册后才能发布；只允许新增可选字段。
- 破坏性变更升级 `schema_version` 主版本，双写过渡，消费者先兼容再切读。
- 消费端必须幂等；死信可查询、可重放。

### 10.5 迁移检查清单

- [ ] 旧代码在新结构下可运行
- [ ] 脚本幂等且有 down/不可逆声明
- [ ] 回填分批可续跑
- [ ] 发布前备份已实际恢复验证
- [ ] Runbook 已补回滚步骤
- [ ] 事件 Schema 兼容性检查通过

---

## 11. 环境与配置

### 11.1 环境矩阵

| 环境 | 数据 | 访问 | 发布方式 |
|---|---|---|---|
| dev | 本地 fixtures/容器 | 无 | 本地运行 |
| test | 合成/脱敏数据 | 项目成员 | CI 自动 |
| staging | 脱敏样本，生产同构 1/4 | 项目成员 | 合并主干自动部署 |
| prod | 真实数据 | 审批后 | 手动触发 + 审批 |

禁止 staging 直连生产库；禁止把生产数据整库拉到本地。

### 11.2 配置与 Secret

- Secret 命名：`<ENV>_<SERVICE>_<KEY>`，如 `PROD_CONTROL_DATABASE_URL`。
- 环境相关值放 GitHub Environments；公共非敏感值放 Repository variables。
- 本地用 `.env.local`，模板 `.env.example` 只放占位值。
- 生产配置由 Helm values + Vault/KMS 注入；仓库不存生产 Kubeconfig。

### 11.3 生产环境保护

```bash
gh api -X PUT repos/${OWNER}/${REPO}/environments/prod -F wait_timer=0
gh secret set PROD_CONTROL_DATABASE_URL --env prod --body "<value>"
```

发布 workflow 声明 `environment: prod`，获得人工确认效果。

### 11.4 配置变更

- 配置、环境变量、workflow 变更一律走 PR。
- 新增/删除变量同步 `.env.example` 与 `docs/runbook.md`。
- PR 描述写“影响哪些环境、如何回退”。

---

## 12. 可观测性最小集

### 12.1 结构化日志字段

```json
{"ts":"2026-12-18T10:00:00Z","level":"info","service":"control-api",
 "trace_id":"...","tenant_id":"tenant-a","region_id":"region-test-1",
 "msg":"device.identity.merged","duration_ms":42,"error_code":null}
```

规则：不记录 L3/L4；`device_id` 如必须记录则使用哈希；不记录请求体；`trace_id` 贯穿请求。

### 12.2 指标

| 指标 | 采集 | 告警阈值（示例） |
|---|---|---|
| 请求量 QPS | 中间件计数 | — |
| 错误率 | 日志/指标 | 5 分钟 > 2% → P1 |
| P95 延迟 | 直方图 | 检测 > 10s、处置 > 5s → P1 |
| 处置成功率 | 业务埋点 | 连续 5 分钟 < 99% → P1 |
| Kafka 积压 | 消费者指标 | 持续增长 10 分钟 → P1 |
| 对账差异 | 对账任务 | 差异 > 0 且 2 个周期未收敛 → P1 |

### 12.3 告警分级

| 级别 | 定义 | 响应 |
|---|---|---|
| P0 | 数据泄露、批量误阻断、核心链路不可用 | 立即回滚/急停，5 分钟响应 |
| P1 | 功能降级、错误率超阈值、处置失败 | 15 分钟内处理 |
| P2 | 单点异常、非核心 | 1 小时内处理 |
| P3 | 体验、文案、非关键 | 次日处理 |

每条告警必须关联 Runbook；无动作的告警视为噪音。

### 12.4 健康检查

- `GET /healthz`：只查依赖连通性，不查业务逻辑。
- 返回 `200` 或 `503` + 失败项名称；不返回内部地址与版本明细。
- 发布后检查顺序：错误率 → P95 → 处置成功率 → Kafka 积压 → 对账 → 日志异常。

---

## 13. 供应链与依赖治理

### 13.1 新依赖准入

| 检查 | 通过标准 |
|---|---|
| 许可证 | MIT/Apache-2.0/BSD/ISC 可直接用；GPL/AGPL 需确认；无 LICENSE 不引入 |
| 活跃度 | 近 12 个月有提交或发布 |
| 体量 | 前端看 gzip 增量；后端看传递依赖数量 |
| 可替代 | 标准库或已有依赖能实现；50 行能解决的不引依赖 |

### 13.2 多生态审计

```bash
pnpm --dir frontend audit --prod --audit-level high
(cd control-plane && ./mvnw dependency-check:check)
cd data-plane && govulncheck ./...
uv run --directory algorithm --with pip-audit pip-audit
```

- lockfile 必须提交；CI 使用 frozen/ci 模式。
- 禁止手工编辑 lockfile。
- 高危漏洞 7 天内修复；无法修复必须有补偿控制。

### 13.3 依赖 PR 要求

- 说明为什么加、替代方案、体积/传递依赖影响。
- 单独成 PR，不与功能混合。
- 大版本升级附迁移说明与回滚方式。

### 13.4 SBOM 与镜像

```bash
syft dir:. -o cyclonedx-json > sbom.json
cosign sign --yes <image>@<digest>
```

随 Release 发布 SBOM；准入控制拒绝未签名或高危镜像。

---

## 14. 发布与兼容

### 14.1 API 与事件

- REST 使用 `/api/v1`；破坏性变更升 `/api/v2`，旧版本至少保留一个 minor 周期。
- 事件必须带 `schema_version`；破坏性变更升级主版本并双写过渡。
- 加字段、加可选参数属于兼容变更。

### 14.2 弃用

标注 `@deprecated` + 文档公告 → 保留 ≥ 1 个 minor → 移除；禁止静默删除。

### 14.3 平台发布

- 平台版本 tag `vX.Y.Z`；镜像 digest 固定；Helm Chart 版本同步。
- 发布顺序：数据库扩展 → 控制面 → 金丝雀区域 → 其余区域。
- 区域发布必须逐区域推进；禁止一次性全区域推送。

### 14.4 Release Notes

只写三类：变了什么（用户视角）、需要用户做什么、已知问题。技术细节留在 `CHANGELOG.md`。

### 14.5 发布前检查

- [ ] 版本号与变更类型匹配
- [ ] Release Notes 已写，无内部链接/主机名
- [ ] 迁移脚本已单独执行并验证
- [ ] 上一稳定版本镜像/Chart 仍在，可回滚
- [ ] 区域灰度与回滚路径已确认
- [ ] SBOM 与镜像签名已生成

---

## 15. 自检清单（AI 交付前逐条验证）

| # | 检查项 | 验证命令 | 期望 |
|---|---|---|---|
| 1 | 主干受保护 | `gh api repos/${OWNER}/${REPO}/branches/${BASE}/protection --jq '.allow_force_pushes.enabled'` | `false` |
| 2 | CI 必过 | 同上 `--jq '.required_status_checks.contexts'` | 含 `verify`、`secret-scan` |
| 3 | 标签齐备 | `gh label list --limit 100 --json name --jq 'length'` | ≥ 19 |
| 4 | CI 可运行 | `gh run list --workflow=ci.yml --limit 1` | 有 `success` |
| 5 | 发布流水线存在 | `gh workflow list` | 含 `ci`、`release`、`codeql` |
| 6 | 依赖更新启用 | `gh api repos/${OWNER}/${REPO}/automated-security-fixes` | `enabled: true` |
| 7 | 模板齐备 | `ls .github/ISSUE_TEMPLATE` | 3 个 yml |
| 8 | 本地门禁可用 | `make verify` | 退出码 0 |
| 9 | 契约可校验 | `make contract-check` | 退出码 0 |
| 10 | 配置可复现 | 读 `CONTRIBUTING.md` | 9 项配置齐全 |
| 11 | 仓库结构合规 | `git ls-files \| rg '(^|/)(node_modules\|target\|dist\|\.env$)'` | 无输出 |
| 12 | 无凭证泄露 | `gitleaks detect --source . --redact` | 无凭证命中 |
| 13 | 无 L3 终端数据 | 2.8.8 清单 | 全部勾选 |
| 14 | 换行与编码统一 | `git ls-files --eol \| rg -v 'i/lf\|i/crlf\|i/none\|i/-text'` | 无输出 |
| 15 | 高风险变更已评审 | 对应 Issue/PR | 有 `risk:high` 与评审记录 |
| 16 | 备份可用 | `git --git-dir=backup/${REPO}.git log --oneline -1` | 可读 |
| 17 | 运维/用户手册齐备 | `test -f docs/runbook.md && test -f docs/user-manual.md && python3 scripts/check_docs.py` | 结构校验 PASS |
| 18 | 手册评审与培训演练留痕 | 读 `docs/runbook.md` 附录 C 与 `docs/user-manual.md` 附录 D | 有日期、参与角色、范围、结果与改进项 |

全部 PASS 后，流程视为“已落地”，之后按 P1–P8 循环，按 R1–R4 维护。
