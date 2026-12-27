# TCGP 前端设计全面审查报告

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-FE-AUDIT-001 |
| 版本 | V1.3 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0；[前端设计最佳实践规范.md](../规范/前端设计最佳实践规范.md) V1.2 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-27，整改复核） |
| 发布日期 | 2026-12-27 |
| 关联文档 | [前端设计最佳实践规范.md](../规范/前端设计最佳实践规范.md)；[system-design.md](design/system-design.md)；[playbook.md](playbook.md)；[runbook.md](runbook.md)；[ADR-0012](adr/0012-portal-realtime-sse.md)；本地工作区审查计划 `.trae/documents/frontend-comprehensive-audit-plan.md`（不随仓库发布） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-27 | 首次发布前端设计全面审查报告（STD-FE-001 全条款对照、技能审查、动态走查与整改建议） | 开发者 | 前端审查 |
| V1.1 | 2026-12-27 | 追加第 9 节整改实施状态与验证证据（F-01～F-20 全部关闭/记录边界） | 开发者 | 前端审查整改 |
| V1.2 | 2026-12-27 | 追加 9.1 最终复验证据（单测/Playwright/视觉/形态 D 走查/make verify-strict）并同步规范基线版本 | 开发者 | 前端审查整改 |
| V1.3 | 2026-12-27 | 将本地 `.trae` 审查计划链接改为工作区路径说明，修复 CI 相对链接检查 | 开发者 | 文档治理 |

## 1. 摘要与总体结论

本轮按 STD-FE-001 V1.1、系统设计 V1.4、playbook V2.0 与 ADR-0012，对 `frontend/**`、前端 Nginx、构建/依赖、`tests/web/**`、`frontend/.artifacts/web/**` 及前端 CI/发布门禁完成只读全面审查；同时调用 `frontend-skill`（产品型 UI 原则）与 `web-design-guidelines`（Web Interface Guidelines）。

- **审查结论**：前端核心安全底座、BFF 调用边界、L3 默认脱敏、认证会话/CSRF/幂等、懒加载与国际化词典覆盖整体质量较好，**未发现 P0 级安全阻断缺陷**；但仍存在 **7 项 P1/MUST 缺口**，主要集中在错误边界、性能预算、RUM/链路追踪、可追溯错误提示、WCAG 2.2 AA 基础（语言声明/缩放）以及技术栈与规范文档不一致。
- **发现统计**：前端相关发现 **19 项**（P0=0、P1=7、P2=10、P3=2）；另有 **1 项环境配置差异**（F-20，非前端代码缺陷）。
- **自动化基线**：`pnpm lint`、`pnpm typecheck`、`pnpm test`（27 files / 160 tests）、`pnpm build` PASS；Playwright 全量 states/axe/security/ops **101 passed**；OpenAPI 类型刷新后 typecheck/test 通过；`pnpm audit --prod --audit-level high` 无已知漏洞。
- **动态基线**：形态 D 生产构建 + 本地测试 OIDC IdP，真实浏览器登录并走查全部 18 个业务路由：1280×720 下无横向溢出；640×360（约 200% 缩放代理）下 `/models` 出现横向溢出；切换到英文后导航英文生效，但 `html lang` 与 `document.title` 仍为中文。
- **性能基线**：首屏预加载 JS+CSS **316,519 B gzip**，超过 STD-FE-001 §8 的 300KB 目标；Lighthouse 桌面登录页 Performance 96 / Accessibility 100 / LCP 1.4s，模拟移动端 Performance 66 / LCP 7.2s；仅有登录页 Lighthouse 结果，登录后页面仅有本地 Performance API 采样。

## 2. 审查范围、依据、技能与环境

### 2.1 审查范围与依据

| 项 | 内容 |
|---|---|
| 代码范围 | `frontend/src/**`（壳层、19 个页面组件、共享组件/API/主题/实时/i18n）、`frontend/nginx/default.conf.template`、`frontend/Dockerfile`、`frontend/vite.config.ts`、`frontend/package.json`、`frontend/index.html` |
| 测试范围 | `frontend/src/**/*.test.ts(x)`、`tests/web/**`、`frontend/.artifacts/web/**` |
| 工程门禁 | `Makefile`、`.github/workflows/ci.yml`、`.github/workflows/release.yml`、`.pre-commit-config.yaml` |
| 规范依据 | [前端设计最佳实践规范.md](../规范/前端设计最佳实践规范.md) §2–§12、附录 A；[system-design.md](design/system-design.md) §5.12/§6.1/§8.3/§8.6/§11.2；[playbook.md](playbook.md) 前端门禁与 P5；[ADR-0012](adr/0012-portal-realtime-sse.md) |
| 调用技能 | `frontend-skill`（产品型应用视觉层级/克制/密度/品牌/utility copy/动效）；`web-design-guidelines`（获取 191 行最新 Web Interface Guidelines 并对照交互/表单/焦点/可访问性/响应式/排版/动效等规则） |
| 计划文件 | 本地工作区 `.trae/documents/frontend-comprehensive-audit-plan.md`（不随仓库发布） |

### 2.2 审查环境与基线

- 仓库 HEAD：`d84b14f`；审查开始时工作区已有 **207 个未提交修改文件**（来自此前审计/文档治理/前端菜单改名等工作，不属于本轮新增变更）。
- 工具版本：Node `v22.24.0`、pnpm `9.15.9`、Playwright `1.66.1`；Lighthouse 通过 `npx --yes lighthouse` 使用 `13.9.1`（非仓库依赖）。
- 运行环境：本机形态 D `docker-compose.prod.yml`（生产构建镜像）+ 本地 Keycloak 测试 IdP `tcgp-test-idp`；使用 `admin` 测试账号进行只读走查（仅登录产生认证审计，不执行业务写操作）。
- 审查证据临时产物位于已忽略的 `.artifacts/frontend-audit/shots/`（5 个关键页面 1280×720 与 640×360 截图）与 `/tmp/tcgp-*`；不进入版本控制。

## 3. 发现清单

> 等级按 STD-FE-001 要求（MUST/SHOULD/MAY）标注；严重度按 P0（安全/合规阻断）→ P1（核心质量/门禁阻断）→ P2（体验/工程缺口）→ P3（优化项）分级。

### 3.1 汇总表

| ID | 条款 | 等级 | 严重度 | 发现摘要 |
|---|---|---|---|---|
| F-01 | §2、§6 | MUST | P1 | 实际技术栈 React 19 / AntD 6 / Vite 8 与规范/设计/playbook 中 React 18 / AntD 5 不一致且无 ADR；仍保留 v5-patch |
| F-02 | §6 | MUST | P1 | 全站缺少 React ErrorBoundary，懒加载失败或渲染异常可导致整页白屏 |
| F-03 | §8 | MUST | P1 | 首屏预加载 JS+CSS 316.5KB gzip > 300KB 预算；无包体预算门禁 |
| F-04 | §11 | MUST | P1 | 无前端 RUM，无出站 traceId/traceparent 透传与错误上报 |
| F-05 | §5.5 | MUST | P1 | 统一错误态缺 `traceId` 展示与复制入口，错误展示分散在各页面 |
| F-06 | §9 | MUST | P1 | `index.html` 静态 `lang="zh-CN"` 与中文 `<title>`，切换英文/品牌后不更新 |
| F-07 | §9、§10 | MUST | P1 | axe 仅覆盖 WCAG 2.1；无 2.2/键盘/焦点/reduced-motion/缩放自动化证据；640×360 下 `/models` 横向溢出 |
| F-08 | §5.2 | MUST | P2 | 全局导航缺少全局搜索、告警入口、帮助、用户菜单 |
| F-09 | §5.3 | MUST | P2 | 表格无列显隐/排序/固定/批量/虚拟滚动等；仅 5/19 页面 URL 持久化筛选分页 |
| F-10 | §5.4、§5.5、§5.6 | MUST/SHOULD | P2 | 无未保存离开拦截；危险操作确认、变更前后差异与审计提示不统一 |
| F-11 | §9 | SHOULD | P2 | i18n 测试仅扫描 `tr("…")` 双引号字面量，动态 `t()` 键与英文缺失回退未全量保障 |
| F-12 | §6 | SHOULD | P2 | SSE 降级轮询未刷新 `nodes`；无 `Last-Event-ID` 续传，事件统计仅在标签 title 中 |
| F-13 | §6、§10 | SHOULD | P2 | AntD 6 废弃 API（Space direction / Alert message）与冗余 v5-patch 产生大量运行期告警 |
| F-14 | §10 | SHOULD | P2 | 无自动化视觉回归基线、仅 Chromium；发布流水线前端仅 build；`pnpm audit` 未入 CI |
| F-15 | §7 | SHOULD | P2 | 前端 Nginx 模板无 HSTS（依赖外层网关）、CSP 无 report-to、供应链/Source Map 细节不足 |
| F-16 | §5.2、§10 | MUST | P2 | 五态/axe fixture 仅覆盖 9/18 页面；`FederationPage` 未复用 `AsyncPage` |
| F-17 | §5.1、§5.2、§9 | SHOULD | P2 | 头部控件在 1280px 换两行、640px 占屏大；顶部重复信息条与原始 UUID；固定 Sider 无响应式；少量硬编码尺寸/颜色 |
| F-18 | §6 | MUST | P3 | `can(permission)` 无 `scope` 参数，与规范 `can(permission, scope)` 签名不一致（权限仅改善体验，服务端仍为边界） |
| F-19 | §6、§10 | MAY | P3 | 大文件集中（bffClient/词典/测试桩）、未引用导出；本地生成的 OpenAPI 类型与当前契约存在 122 行漂移，需先 `gen:api` |
| F-20 | 非前端缺陷（部署配置） | — | P2 | 形态 D 数据面未启用 `LISTS_ENABLED`/`AUTONOMY_ENABLED`/`DATASOURCE_ENABLED`/`AUDIT_ARCHIVE_ENABLED`，造成 4 个页面请求 404 |

### 3.2 详细发现

#### F-01 技术栈版本与规范/设计/playbook 不一致（MUST，P1）

- **证据**：`frontend/package.json` L18-24、L45 实际为 `react/react-dom 19.3.1`、`antd 6.7.4`、`vite 8.4.5`、`vitest 5.1.2`；`规范/前端设计最佳实践规范.md` L34、L103 写 React 18 / Ant Design 5；`docs/design/system-design.md` L550、`docs/playbook.md` L77/L200/L1564、`CONTRIBUTING.md` L24 同样写 React 18 + AntD 5；`frontend/src/main.tsx` L1 仍导入 `@ant-design/v5-patch-for-react-19`。全仓库未检索到 React 19/AntD 6/Vite 8 大版本升级 ADR。
- **影响**：规范/设计事实源与实际实现不一致，后续升级、招聘/评审、依赖安全评估失去唯一基线；兼容垫片与废弃 API 增加运行期告警。
- **复现**：查看 `frontend/package.json` 与上述规范行；执行 `cd frontend && pnpm test` 可见 AntD 告警。
- **建议**：由架构决策二选一：① 新增 ADR 批准 React 19/AntD 6/Vite 8 升级并同步规范、设计、playbook、CONTRIBUTING；② 恢复到文档基线。若选 ①，同步移除 `@ant-design/v5-patch-for-react-19` 与废弃 API。**需 ADR。**

#### F-02 缺少 React 错误边界（MUST，P1）

- **证据**：静态扫描 `ErrorBoundary|componentDidCatch|getDerivedStateFromError` 在 `frontend/src` 为 0 命中；`frontend/src/App.tsx` L11-29 全部路由为 `lazy()`，L59-61 的 `LazyPage` 仅包 `Suspense`；L63-237 无错误边界。
- **影响**：懒加载 chunk 失败、组件渲染异常或数据形状异常会拖垮整个门户白屏，违反 STD-FE-001 §6“关键页面必须有错误边界，单个模块失败不得拖垮整个门户”。
- **复现**：在浏览器阻断任一 `*-Page-*.js` chunk 或让页面组件抛错。
- **建议**：新增通用 `PageErrorBoundary`（捕获渲染/懒加载错误，展示可重试/返回首页/错误 ID，上报带页面+租户+区域，不展示堆栈与内部地址），包裹 `LazyPage`/`Outlet`，并补 Vitest + Playwright 故障注入测试。

#### F-03 首屏 JS 预算超限且无预算门禁（MUST，P1）

- **证据**：当前 `frontend/dist/index.html` 的 7 个预加载/入口资源实测合计 `raw=993,205 B` / `gzip=316,519 B`；其中 `AppearanceContext-D00gs4U8.js` `raw=562,633 B` / `gzip=181,161 B` 为首屏最大共享块；`frontend/vite.config.ts` L16-35 仅显式拆分 `vendor-react`/`vendor-query`；仓库无包体预算脚本/CI 门禁；Lighthouse 登录页报告 unused JS 约 515 KiB、total byte 1,030 KiB。对照 STD-FE-001 §8 L129 首屏 JS gzip ≤300KB（单路由 chunk 最大 DeviceListPage 13.0KB gzip，满足 ≤150KB）。
- **影响**：首屏下载/解析成本高，弱网与移动场景 LCP 严重退化；Lighthouse 移动模拟 Performance 66 / LCP 7.2s。
- **复现**：构建后统计 `frontend/dist/index.html` 预加载资源的 gzip 大小；运行 Lighthouse 登录页。
- **建议**：分析 AntD 共享运行时与 `AppearanceContext` 分块来源（按需引入/更细 vendor 拆分/lazy 低优先级组件），移除不必要的首屏依赖；增加 `size-limit`/Node 断言与 CI 预算门禁（首屏 ≤300KB gzip、单路由 ≤150KB、回退 >10% 阻断）。

#### F-04 缺少前端 RUM 与 trace 透传（MUST，P1）

- **证据**：静态扫描 `RUM|web-vitals|sendBeacon|performance.mark|performance.measure` 0 命中；`frontend/src/shared/api/bffClient.ts` L227-238 构建请求头未生成或透传 `traceparent`/`X-Trace-Id`，仅在登录入口 L546 读取响应 `X-Trace-Id`；无前端异常/API 错误率/慢请求/操作路径上报实现。STD-FE-001 §11 L169-170 要求 RUM 与请求 traceId 透传、错误上报带 traceId/页面/租户/区域且不含 L3；`system-design.md` §11.2 要求统一追踪上下文。
- **影响**：线上性能/JS 异常/API 失败无法按发布版本与租户区域观测，故障定位依赖后端日志；G6 发布后观察缺少前端数据支撑。
- **建议**：接入轻量 RUM/错误上报适配器（web-vitals、全局 error/unhandledrejection、API 失败与慢请求匿名统计；不采集 L3 明文，脱敏租户/区域维度），为 BFF 请求生成/透传 `X-Trace-Id` 或 `traceparent`，并在测试中验证 header 与 payload 脱敏。

#### F-05 错误提示缺统一 `traceId` 复制入口（MUST，P1）

- **证据**：`frontend/src/shared/components/AsyncStates.tsx` L39-50 的 `ErrorState` 仅展示固定中文提示，不接受/展示具体 `traceId`，无复制按钮；仅 `ActionStatusPage.tsx` L585、`AlertsPage.tsx` L1057/L1162、`LoginPage.tsx` L146/L195 局部展示 traceId；静态扫描 `navigator.clipboard|clipboard.writeText` 为 0；各页面存在多套 `errorText`/`*FailureOf` 局部映射。对照 STD-FE-001 §5.5 L90“失败提示必须包含统一错误码、可读原因与 traceId 复制入口；禁止展示堆栈或内部地址”。
- **影响**：用户/运维反馈问题时无法一键提供 traceId；错误提示不一致，部分页面缺少错误码或下一步操作。
- **建议**：抽取统一 `ApiErrorNotice`（错误码 + 可读原因 + 下一步建议 + traceId + 复制按钮 + `aria-live`），供 `AsyncPage` 与页面 mutation 错误复用；全局禁止展示原始异常栈/内部 URL；补充组件单测与 Playwright 断言。

#### F-06 `html lang` 与 `document.title` 不随语言/品牌更新（MUST，P1）

- **证据**：`frontend/index.html` L2 `<html lang="zh-CN">`、L6 `<title>终端合规治理平台</title>` 为静态值；`frontend/src/shared/portal/AppearanceContext.tsx` L117-175 仅更新 AntD `ConfigProvider locale`/主题/文案，无 `document.documentElement.lang` 或 `document.title` 更新。真实浏览器走查：切换 `#locale-switch` 到 `en-US` 后导航显示英文，但 `lang="zh-CN"`、`title="终端合规治理平台"`。违反 STD-FE-001 §9 WCAG 2.2 AA（WCAG 3.1.1）及品牌配置要求。
- **影响**：屏幕阅读器语言发音/翻译错误，浏览器标签页与分享卡片仍显示默认中文品牌；门户品牌配置不完整。
- **建议**：在 `AppearanceContext` 增加 effect 同步 `document.documentElement.lang`、`dir`、`document.title`（优先品牌/文案覆盖与当前语言），并纳入 Vitest + Playwright 断言。

#### F-07 WCAG 2.2 AA 覆盖与缩放/响应式验证不足（MUST，P1）

- **证据**：
  - `tests/web/axe/accessibility.spec.ts` L16、L42 仅使用 `wcag2a/wcag2aa/wcag21a/wcag21aa`，未覆盖 WCAG 2.2 AA 新增规则；`tests/web/axe/accessibility.spec.ts` 仅断言 9 个 fixture 页面 + 英文 Overview。
  - 真实浏览器 640×360（约 1280×720 的 200% 缩放代理）实测 `/models` `scrollWidth=679`/`clientWidth=640` 横向溢出；其余 17 页无横向溢出。
  - 静态扫描 `@media|useBreakpoint|Grid.useBreakpoint` 0 命中；`prefers-reduced-motion` 0 命中；`frontend/src/app/PortalLayout.tsx` L309 固定 `Sider width={208}`；无键盘焦点/对比度/缩放专项测试，Playwright 仅 Chromium。
  - 正面：存在 skip-link（L142-144）、`main-content tabIndex={-1}`、表格 `role=region/tabIndex/caption`、`PageLoading role=status aria-live=polite`、面包屑/导航语义等。
- **影响**：不满足 STD-FE-001 §9 的 WCAG 2.2 AA 与“关键页面 200% 缩放不横向滚动”；辅助技术用户与缩放用户可能无法完整使用。
- **建议**：升级 axe 规则标签到 `wcag22aa` 并修复新增违例；增加键盘/焦点顺序、焦点可见性、reduced-motion、1280×720 与 640×360/200% 缩放、200% 浏览器缩放的 Playwright 测试；为 `Sider` 增加响应式折叠/抽屉与表格/筛选区换行；记录未覆盖项的真实浏览器手工走查。

#### F-08 全局导航缺少搜索、告警入口、帮助、用户菜单（MUST，P2）

- **证据**：`frontend/src/app/PortalLayout.tsx` 的 `NAV_PATHS`（L27-46）只包含 18 个页面路径；顶部栏 L139-307 包含语言/时区/实时状态/租户/区域/角色/MFA/刷新/退出，但没有全局搜索、告警快捷入口、帮助入口、用户下拉菜单；STD-FE-001 §5.2 L63 明确要求这四类导航能力。
- **影响**：用户无法从任意页面快速搜索对象/规则/告警或获取帮助；不符合平台门户规范。
- **建议**：在不新增后端聚合复杂度前提下补充：全局搜索（至少跳转设备/告警/规则并支持 `/` 快捷键，或明确一期仅页面内搜索的例外决策并记录）、告警入口（带未闭环数量 Badge，复用现有 `/api/v1/alerts` 查询）、帮助（指向 runbook 或帮助文档）、用户菜单（会话信息/刷新/退出/语言时区设置）；补对应 Playwright 断言。

#### F-09 数据表格与 URL 状态能力不足（MUST，P2）

- **证据**：`frontend/src/shared/components/DataTable.tsx` L12-26 仅支持 `caption/columns/rows/rowKey/page/pageSize/total/onPageChange`，无列显隐/列顺序/固定列/排序/行选择/批量操作/虚拟滚动/游标分页；L120-130 只有上一页/下一页。仅 5/19 个 `*Page.tsx` 使用 `useSearchParams`（`DeviceListPage`、`ComplianceResultsPage`、`ActionStatusPage`、`AlertsPage`、`AuditQueryPage`）；`RulesPage`、`PoliciesPage`、`ConfigsPage`、`ListsPage`、`FederationPage`、`AutonomyPage`、`ReportsPage`、`ModelsPage`、`AccessPage`、`DatasourcesPage`、`SettingsPage`、`RuntimePage`、`OverviewPage`、`LoginPage` 未使用 URL 状态。无 `debounce`/`useDebounce` 命中。STD-FE-001 §5.3 L69-76。
- **影响**：刷新/分享/返回无法恢复筛选与分页；大列表/批量场景效率不足；筛选项无法保存视图。
- **建议**：为 `DataTable` 增加可选列配置、排序、行选择与统一 URL 同步 hook（或逐步替换关键列表为 AntD Table 的受控方案并评估包体）；筛选输入加防抖；核心设备/告警/处置/审计/规则页面完成 URL 状态与保存视图设计；批量操作显示数量/影响范围/不可逆提示并要求二次确认+原因。

#### F-10 表单离开保护、危险操作确认与差异/审计提示不统一（MUST/SHOULD，P2）

- **证据**：静态扫描 `beforeunload|useBlocker|unstable_usePrompt` 0 命中；`Modal.confirm` 仅 6 处（`SensitiveValue.tsx:31`、`RulesPage.tsx:430/441`、`AutonomyPage.tsx:292`、`ListsPage.tsx:725/856`）；大量写操作页面（策略、配置、数据源、模型、报表订阅、系统设置等）直接 Modal 表单提交，缺少统一“变更前/变更后差异 + 二次确认 + 原因填写 + 审计提示”；`SensitiveValue` 已具备 L3 明文二次确认与审计状态展示。
- **影响**：误提交/误离开导致配置或规则变更风险；审批与审计提示体验不一致，难以满足 STD-FE-001 §5.4/§5.5/§5.6。
- **建议**：抽取 `useUnsavedChanges`/路由拦截与统一 `DangerConfirm`/`DiffView`/`AuditHint` 组件；按风险分级要求：名单导入/删除、策略发布/回滚、规则停用、批量处置、配置发布等必须二次确认+原因+影响范围；对敏感字段复制（如未来提供）增加二次确认。

#### F-11 国际化测试与词典治理边界（SHOULD，P2）

- **证据**：`frontend/src/shared/portal/i18n.test.ts` L112 仅正则扫描 `tr("...")` 双引号字面量（L120 扫描数 >1700）；未覆盖动态模板键 `t(\`nav.${...}\`)`/`portal.copyKey.${...}`、`translate()` 英文缺失回退中文（`i18n.ts` L263 附近）、复数/数字/货币格式；`messages-en.ts` 单文件约 1993 行（`EN_TEXT` 约 1985 键）；`i18n.test.ts` 对 `localized()` 直接调用覆盖但未做源码级 `localized({...})` 完整扫描。正面：现有 `tr()` 扫描无不匹配，英文无中文残留，占位符一致。
- **影响**：新增动态 key 或外层文案漏译时可能悄悄中英混排；大词典维护与审查困难。
- **建议**：扩展静态扫描（单/双引号/模板字面量/动态 key 注册表）、增加全量 key 对齐断言与缺失英文 fail-fast（生产可保留中文回退但测试阻断）；按业务域拆分英文词典或生成校验清单；补充数字/货币/复数格式化测试（当前时间/时区已使用 `Intl.DateTimeFormat`）。

#### F-12 实时 SSE 降级与状态细节（SHOULD，P2）

- **证据**：`frontend/src/app/PortalLayout.tsx` L102-106 的 `onFallback` 仅 invalidate `["alerts"]`/`["actions"]`，未刷新 `["nodes"]`；`frontend/src/shared/realtime/useRealtimeEvents.ts` L36 轮询 15s、L39-42 指数退避 1-30s、L142-146 `eventId` 去重窗口 500、L134-139 进入轮询；无 `Last-Event-ID` 续传；`eventCount/lastEventAt` 仅在顶部 Tag 的 `title` 属性暴露。正面：SSE 已由 ADR-0012 记录并复核，具备断线退避、去重、降级与恢复。
- **影响**：降级期间节点状态可能陈旧；长连接断开后无法补消费；用户难以感知实时连接事件统计。
- **建议**：`onFallback` 同时刷新 `nodes` 或增加统一失效钩子；评估 `Last-Event-ID` 续传；在顶部/专用状态面板显式展示重连状态、最近事件时间与事件计数；补充降级/恢复单元测试（现有 `useRealtimeEvents.test.ts` 5 tests 可扩展）。

#### F-13 AntD 6 废弃 API 与冗余 v5-patch 运行期告警（SHOULD，P2）

- **证据**：`frontend/src/main.tsx` L1 仍导入 `@ant-design/v5-patch-for-react-19`；基线单测输出中出现 **7819 条 AntD 告警**：`[antd: Space] direction deprecated` 6555 条、`[antd: Alert] message deprecated` 1206 条、`Descriptions` 55 条、`Modal` 3 条；静态扫描 `<Space direction="...">` 227 处、`<Alert ... message=...>` 114 处。已有 `.artifacts/web/real-pages/browser-report.json` 同样记录 v5-patch 冗余警告。STD-FE-001 §10 要求“不得有 console error”，当前虽为 warning，但生产/测试噪声高且属废弃 API。
- **影响**：AntD 未来版本移除废弃 API 时存在破坏风险；测试日志噪声掩盖真实告警；Lighthouse `errors-in-console` 也受运行期噪声影响。
- **建议**：结合 F-01 决策升级迁移：移除 v5-patch（若 AntD 6 原生支持 React 19）、批量替换 `Space direction`→`orientation`、`Alert message`→`title`（按 AntD 6 实际 API）、修复 `Descriptions/Modal` 告警；在 CI 加 console error/warning 阈值检查。

#### F-14 测试与发布门禁缺口（SHOULD，P2）

- **证据**：`tests/web` 9 个 spec 中 `toHaveScreenshot` 为 0；三个 Playwright 配置（`tests/web/playwright.config.ts` L27、`playwright.journey.config.ts` L25、`playwright.oidc.config.ts` L23）均只配置 `browserName: "chromium"`；`.github/workflows/release.yml` L237-242 `publish-frontend` 只执行 `pnpm install --frozen-lockfile && pnpm gen:api && pnpm build`，不重跑 lint/typecheck/test；CI 已含 `verify`（L75-83 gen/lint/typecheck/test/build）、`e2e-mainline`（L343/L347）、`oidc-login-e2e`（L377），但无 `pnpm audit --prod --audit-level high`、无 Lighthouse/包体预算步骤；本次重跑前 `frontend/.artifacts/web/states/junit.xml` 仅 35 tests，重跑后恢复 **101 passed / 0 failures**（1.4m），说明历史证据存在时效/局部运行漂移风险。
- **影响**：视觉/浏览器回归与性能回退缺乏自动化门禁；发布制品构建前未强制复核；证据容易被局部运行覆盖误导。
- **建议**：按 STD-FE-001 §8/§10 增加视觉回归基线（主题/表格/表单/图表至少各 1 组）、Firefox ESR/WebKit/Edge/Chrome 矩阵（至少 nightly 或发布前）、Lighthouse CI/包体预算门禁、`pnpm audit` 入 CI；发布流水线复用或依赖上游 verify 证据；保留全量 states 产物并标注执行范围/时间。

#### F-15 安全响应头与供应链细节（SHOULD，P2）

- **证据**：`frontend/nginx/default.conf.template` L9-13 已设置 `X-Content-Type-Options`、`X-Frame-Options`、`Referrer-Policy`、`Permissions-Policy`、CSP（`script-src 'self'` 等），但未设置 `Strict-Transport-Security`、无 CSP `report-to`；形态 D 外层网关 `deploy/compose/prod/gateway-nginx.conf` 已设置 HSTS，因此部署效果取决于入口层；CSP `style-src 'unsafe-inline'` 为 AntD css-in-js 所需（报告中记录例外）；无 `Cross-Origin-Opener-Policy`/`Cross-Origin-Resource-Policy`；`frontend/package.json` 部分依赖使用 `^`/主版本范围（锁定于 `pnpm-lock.yaml`）；Lighthouse 登录页 best-practices 96（缺 source maps、无现代 HTTP 提示）。
- **影响**：直接暴露前端 Nginx 或更换入口时可能遗漏 HSTS；CSP 违例无收集渠道；供应链门禁不完整。
- **建议**：在 Nginx 模板或明确入口契约中统一 HSTS 与安全头测试（含 `curl -I` 校验）；评估 CSP report-to/COOP/CORP；在 CI 加 `pnpm audit --prod --audit-level high` 与依赖版本收敛策略；确认生产 source map 策略（不公开发布或上传监控平台）。

#### F-16 五态/axe 页面覆盖不足与 FederationPage 例外（MUST，P2）

- **证据**：`tests/web/fixtures.ts` `PAGE_FIXTURES` 仅 9 个路径：`/overview`、`/devices`、`/compliance-results`、`/actions`、`/alerts`、`/rules`、`/audit`、`/runtime`、`/models`；`frontend/src/features` 19 个 `*Page.tsx` 中 `LoginPage`/`FederationPage` 未使用 `AsyncPage`（静态扫描）；axe 仅覆盖 fixture 页面 + 英文 Overview；真实走查全部 18 路由页面均可打开（除 F-20 环境 404 外），但无全页面五态/axe 自动化。
- **影响**：策略、配置、名单、联邦、自治、报表、权限、数据源、设置等页面在加载/空/403/部分失败/超时与 axe 方面缺少统一自动化保障。
- **建议**：扩展现有 `PAGE_FIXTURES` 与 mock 桩覆盖全部业务页面（至少关键 CRUD 页）；将 `FederationPage` 接入 `AsyncPage` 或明确其五态行为并补测试；补充英文页面 axe 扫描。

#### F-17 设计系统与产品 UI 评估（frontend-skill / Web Interface Guidelines，SHOULD，P2）

- **证据/观察**（截图见 `.artifacts/frontend-audit/shots/`）：
  - 1280×720 下头部控件（语言/时区/实时状态/租户/区域/角色/MFA/刷新/退出）换行成约两行，深色头部高度增加；640×360 下头部占屏接近一半，固定 `Sider width={208}` 使主内容区仅约 430px，内容压缩严重（`/models` 横向溢出 679/640）。
  - 顶部连续出现“数据范围”提示条（含原始 `tenant_id`/`region_id` 长 UUID、会话 trace Id）与页面内“数据来源与边界/说明”提示条，首屏信息密度高且重复；UUID/会话 Id 等调试信息在普通用户界面突出，utility 信息与诊断信息层级未分离。
  - 正面：深色侧栏/头部与蓝色主色形成一致品牌壳层；页面标题/面包屑/标签/空态/五态清晰；卡片使用整体克制（Runtime 页以功能卡片分区，其他页多用表格/Alert/Descriptions，无营销式堆砌）；状态色配合文字/Tag（如“已阻断”“在线”），未仅靠颜色表达；文案以状态与操作说明为主。
  - 令牌：`frontend/src/app/theme.ts` 已统一主色/语义色/圆角/字号；但 `frontend/src/index.css` L26-28 直接硬编码 `#135200`；全源码存在 5 处 `fontSize` 字面量及若干固定 `width/height/padding` inline style（`PortalLayout`、页面筛选区等），与 §5.1“禁止散落字号/间距”存在偏差。
  - Web Interface Guidelines 对照：语义按钮/链接/标签/表格与 `aria-label` 较完整（`aria-*`/`role` 124 处、label/aria-label 120 处）；但 `autoComplete=0`、`name=0`（Input 152/Select 9/TextArea 12 处），无 `prefers-reduced-motion`、无 `scroll-margin-top`、无 `tabular-nums`/`text-wrap`、无 `translate="no"` 保护原始标识、无 unsaved navigation 提示、URL 状态覆盖不足（见 F-09/F-10）。
- **影响**：高频顶部控件占用过大、关键业务区域被挤压；调试信息暴露过多降低专业感；缩放/小屏可用性差；设计令牌一致性受损。
- **建议**（不阻断但建议纳入设计整改）：重构头部为“主操作 + 更多菜单/用户菜单”，租户/区域切换保持一行并收起次要控件；合并重复信息条，原始 UUID 隐藏到工具提示/详情，主界面使用业务名；Sider 在窄屏折叠为抽屉或可收起；将 `#135200`/尺寸/间距改为令牌；按 Guidelines 补 `name/autocomplete`、reduced-motion、`tabular-nums` 等；保持现有克制卡片与状态标签优点。

#### F-18 `can(permission)` 缺少 scope 参数（MUST，P3）

- **证据**：`frontend/src/shared/portal/PortalContext.tsx` L66、L311 `can: (permission) => role.permissions.includes(permission)`；STD-FE-001 §6 L110 要求 `can(permission, scope)`；现有页面权限门通过 `AsyncPage forbidden={!canRead}` 展示 403 解释页，未出现空白/404 伪装（符合后者）；服务端仍是唯一授权边界。
- **影响**：当前角色权限点模型可用，但缺少显式 scope 语义，未来资源级/区域级前端隐藏逻辑可能被误用或与后端不一致。
- **建议**：评估扩展 `can(permission, scope?)` 或明确记录前端仅做功能级（非资源实例级）权限体验的决策；保持服务端强制校验与 403 测试。

#### F-19 代码体量、死代码与类型生成基线（MAY，P3）

- **证据**：`frontend/src/shared/api/bffClient.ts` 3551 行、`shared/portal/messages-en.ts` 1993 行、`src/setupTests.ts` 3501 行、`tests/web/fixtures.ts` 3398 行；`DeviceListPage.tsx` 1588、`AlertsPage.tsx` 1256、`PoliciesPage.tsx` 1232、`ListsPage.tsx` 1212、`ModelsPage.tsx` 1206、`ReportsPage.tsx` 1188、`AuditQueryPage.tsx` 1170 行；`bffClient.ts` L190/L194 `getPortalAuthMode`/`currentCsrfToken` 仅定义未见引用。审查开始时 `src/api/generated` 与当前 `contracts/openapi` 重新生成结果存在 **122 行差异**（`configs.d.ts` 新增写接口必需 `Idempotency-Key`、`lists.d.ts` 新增 `updateList`/`disableList` 操作），刷新后 `pnpm typecheck` 与单测通过；生成物按 `.gitignore`/脚本注释不入库，CI 每次先生成，故该差异主要影响本地基线若未先执行 `pnpm gen:api`。
- **影响**：大文件降低 review 粒度、增加 mock/契约漂移与合并冲突概率；未引用导出增加维护噪声；本地类型未刷新会造成与 CI 行为不一致。
- **建议**：按业务域拆分 `bffClient` 与英文词典；将 `setupTests`/`fixtures` 拆为共享 mock 工厂；删除未引用导出或补使用；在本地 `postinstall`/Makefile 前端检查前强制 `pnpm gen:api`；CI 保持“生成两次 diff”策略。

#### F-20 环境差异：形态 D 数据面功能开关未启用导致 4 个页面 404（非前端代码缺陷，P2）

- **证据**：真实浏览器走查中以下请求返回 404 并在控制台记录 404：
  - `/api/v1/lists?page=1&pageSize=20`（ListsPage）
  - `/api/v1/regions/22222222-2222-4222-8222-222222222222/autonomy/status`（AutonomyPage）
  - `/api/v1/audit:archives`、`/api/v1/audit:deletion-proofs`、`/api/v1/audit:archives:verify`（AuditQueryPage）
  - `/api/v1/datasources?page=1&pageSize=50`（DatasourcesPage）
  数据面日志显示这些请求在数据面 404；`data-plane/internal/config/config.go` L710/L751/L756/L775 默认 `AUTONOMY_ENABLED`/`DATASOURCE_ENABLED`/`LISTS_ENABLED`/`AUDIT_ARCHIVE_ENABLED=false`，当前 `/etc/tcgp/data-plane.env` 未开启；控制面 BFF 路由实际存在（`ListController`、`RegionAutonomyController`、`AuditArchiveController`、`IngestController`）。此外每次页面切换 `GET /api/v1/bff/events` 出现 `net::ERR_ABORTED` 属浏览器关闭旧 SSE 流的预期行为，不计为缺陷。
- **影响**：本地形态 D 走查时相关页面进入错误/空态并产生 404 控制台错误；不影响前端源码逻辑结论，但说明形态 D 生产配置模板/runbook 未列出可选数据面功能开关。
- **建议**：在形态 D `data-plane.env.example`/runbook 中明确 `LISTS_ENABLED=true`、`AUTONOMY_ENABLED=true`、`DATASOURCE_ENABLED=true`、`AUDIT_ARCHIVE_ENABLED=true` 等生产功能开关及依赖（并在本地测试环境启用）；前端对 404 使用统一错误提示（归入 F-05）。

## 4. STD-FE-001 规范追溯矩阵

| 条款 | 要求等级 | 结论 | 证据/发现 |
|---|---|---|---|
| §2 规范性引用 | MUST | 部分符合 | WCAG 2.2/OWASP 引用明确；但实际 React 19/AntD 6/Vite 8 与 L34 的 React 18/AntD 5 不一致（F-01） |
| §4 设计原则 | MUST | 部分符合 | 安全默认（`SensitiveValue` 默认脱敏 + 二次确认 + 审计提示）、区域切换同步（App.test 160 通过 + 实走查 18 路由）通过；一致可解释/高密度方面存在头部拥挤、重复横幅、原始 UUID（F-17）；可访问/国际化存在 F-06/F-07/F-11 |
| §5.1 设计令牌 | MUST | 部分符合 | `theme.ts` 统一主色语义色；`index.css:26-28` 硬编码 `#135200`；5 处 `fontSize` 与固定 inline 尺寸（F-17）；品牌/主题色可配置，但 `index.html` 标题静态（F-06） |
| §5.2 页面骨架 | MUST | 部分符合 | 租户/区域切换与面包屑/数据范围同步通过；17/19 页使用 `AsyncPage`，`FederationPage`/`LoginPage` 例外（F-16）；全局导航缺搜索/告警/帮助/用户菜单（F-08）；原始 UUID 与重复 info 横幅（F-17） |
| §5.3 数据表格 | MUST | 部分符合 | 服务端分页 + 语义表格/横向滚动/`caption` 通过；仅 5/19 页 URL 状态；无列显隐/顺序/固定/排序/批量/虚拟滚动/游标分页/保存视图，筛选无防抖（F-09） |
| §5.4 表单与审批 | MUST/SHOULD | 部分符合 | 已具备部分审批状态/生效窗口/双人复核/规则校验与发布回归（单测/Playwright 通过）；无未保存离开拦截；危险操作确认/原因/差异展示不统一；规则编辑部分能力需逐页复核（F-10） |
| §5.5 反馈与状态 | MUST | 部分符合 | 五态组件、部分处置状态/审计提示、幂等重放提示存在；`AsyncPage` ErrorState 无具体 traceId 与复制按钮，错误映射分散（F-05）；部分页面用 Toast 代替持续状态提示（建议细化） |
| §5.6 时间与敏感数据 | MUST/SHOULD | 部分符合 | `format.ts` 使用 `Intl.DateTimeFormat` 并标注时区，UTC 传输符合；L3 默认脱敏、明文权限+审计确认符合；无相对时间/绝对时间悬浮提示（若采用需补 F-17/记录决策）；复制敏感字段确认当前无复制功能；无敏感数据入 URL/Storage/日志（静态扫描通过） |
| §6 前端架构 | MUST | 部分符合 | 仅调用 BFF、目录按 features/shared、TanStack Query、19 路由懒加载、OpenAPI 类型生成（刷新后通过）符合；技术栈偏差（F-01）、缺 ErrorBoundary（F-02）、`can(permission)` 缺 scope（F-18）、SSE 替代 WebSocket 已 ADR-0012 复核但节点降级遗漏（F-12）、实时/状态实现基本可用 |
| §7 安全 | MUST | 部分符合 | 无 `dangerouslySetInnerHTML`/`eval`/`console.*`；无令牌 localStorage（仅语言/时区）；OIDC 只发 `X-Region-Id`、CSRF 双提交、幂等键、错误模型与登录防降级通过；Nginx CSP 等已配置但模板无 HSTS（依赖网关）、CSP 无 report-to；依赖审计本次手工通过但未入 CI（F-15） |
| §8 性能 | MUST | 不符合 | 首屏 JS+CSS 316.5KB gzip >300KB（F-03）；单路由 chunk 最大 13.0KB 达标；路由懒加载/无大图符合；无防抖、无 CI 包体预算/Lighthouse 门禁、Lighthouse 仅登录页（桌面 96 / 移动 66，LCP 7.2s 移动模拟）；RUM 缺失（F-04） |
| §9 可访问性与国际化 | MUST | 部分符合 | skip-link、语义表格、120 处 label/aria-label、五态 `aria-live`、双语词典 1985 键与 1700+ `tr()` 扫描通过；`html lang`/title 不切换（F-06）、axe 仅 WCAG 2.1、无键盘/焦点/reduced-motion/缩放测试、640×360 `/models` 溢出（F-07）、动态 key/复数货币测试缺口（F-11） |
| §10 测试与质量门禁 | MUST/SHOULD | 部分符合 | Vitest 27 files/160 tests、Playwright 101 passed、axe 9+页面通过、CI verify/e2e-mainline/oidc-login-e2e 存在、pre-commit 有 secret/deps 门禁；无视觉回归基线、仅 Chromium、无 Firefox/Safari/Edge、发布流水线前端仅 build、`pnpm audit` 未入 CI、AntD 告警噪声、历史 states 证据曾为局部 35 tests（F-13/F-14/F-16） |
| §11 可观测性 | MUST | 不符合 | 无 RUM（加载/API 错误率/慢请求/JS 异常/路径）、无请求 trace 透传/错误上报；仅错误响应读取 traceId；无按租户/区域灰度埋点（F-04） |
| §12 交付物与评审门禁 | MUST/SHOULD | 部分符合 | 文档/runbook/验收报告与权限矩阵有较完整积累；缺每页统一的五态状态稿/设计令牌说明/性能与安全自查交付清单的逐页索引；P5 自审+AI 复核记录需补可追溯 PR 评论（建议纳入整改模板） |
| 附录 A PR 检查清单 | MUST | 部分符合 | 只调 BFF/租户区域/脱敏/五态/无敏感入 URL Storage/类型 Lint 单测 E2E 基本具备；错误复制、离开拦截、危险操作原因、首屏预算、埋点/错误上报、页面说明与权限矩阵、全页面视觉回归存在缺口（对应 F-03/F-05/F-10/F-14/F-16/F-17） |

### 4.1 系统设计与需求映射

| 需求/设计 | 结论 | 证据/说明 |
|---|---|---|
| FR-POR-01 门户页面（全球态势/区域/设备/规则/策略/名单/告警/报表/审计/用户管理） | 符合（开发态） | 18 个业务路由均可经 OIDC 登录打开；全量 states 101 passed；live 走查 18 路由均有标题/无 1280 溢出；F-20 环境开关导致部分数据 404（非前端页面缺失） |
| FR-POR-02 门户品牌/主题/文案配置 | 部分符合 | `AppearanceContext` + `PortalAppearancePanel` + V23 版本流 + Playwright 2 tests 通过；`html lang`/title 未同步（F-06），部分硬编码颜色（F-17） |
| FR-POR-03 实时推送与断线重连 | 部分符合（SSE 等价性已 ADR-0012 复核） | `useRealtimeEvents` 退避/去重/降级/SSE 通过单测；`onFallback` 漏 `nodes`、无 Last-Event-ID、目标代理长连接 M6-08 未验证（F-12） |
| NFR-I18N-01 中英双语/时区 | 部分符合 | 1985 英文键、1700+ `tr()` 扫描、时区 `Intl` 展示通过；`html lang`/title 未切换、动态 key 与复数/货币测试不足（F-06/F-11） |
| NFR-PERF-01~05 / 页面性能 | 部分符合（前端部分） | 路由懒加载与单路由 chunk 达标；首屏 JS 预算超限、无 RUM、无目标网络 Lighthouse 证据（F-03/F-04）；API P95/检测/处置时延属后端/M6-08 |
| system-design §5.12 门户与 BFF | 部分符合 | BFF 聚合/统一错误/会话/SSE 具备；导航能力、五态覆盖、错误 traceId 复制、RUM 缺口（F-04/F-05/F-08/F-16） |
| system-design §8.3/§8.6/§11.2 | 部分符合 | TLS/安全头/审计导出 UI/幂等通过；HSTS 依赖外层网关、无 CSP report-to、无前端追踪上下文（F-04/F-15） |

## 5. 前端设计技能评估

### 5.1 `frontend-skill`（产品型应用 UI 原则）

| 维度 | 评价 | 依据/建议 |
|---|---|---|
| 视觉层级与品牌 | 较好 | 深色头部/侧栏 + 蓝色主色、页面标题/区域 Tag/面包屑层级清晰；`AppearanceContext` 支持品牌/主题配置；但顶部控件过多导致 1280px 换两行、640px 占屏（F-17） |
| 布局克制与密度 | 部分符合 | 卡片使用总体克制，信息以表格/Descriptions/Alert 为主；但连续两条顶部提示（数据范围 + 页面说明）导致首屏拥挤，固定 Sider 挤压小屏内容；建议合并提示、响应式折叠侧栏 |
| utility copy | 部分符合 | 状态标签、空态说明、操作按钮均直接、可行动；但头部/横幅暴露原始 tenant/region UUID 与长会话 Id，技术诊断信息不应占据主视觉；建议业务名优先、ID 收取到 tooltip/详情 |
| 状态与反馈 | 较好 | 五态组件、Tag 文字+颜色双编码、告警/审计提示覆盖广；错误态需要统一 traceId/复制（F-05） |
| 动效 | 基本符合 | 无营销式/复杂动画，依赖 AntD 默认过渡；未提供 reduced-motion 覆盖（F-07） |
| 可访问性 | 部分符合 | skip-link/语义结构/表格 caption/加载 live 区域存在；`html lang`、axe 2.2、键盘/焦点/缩放测试缺口（F-06/F-07） |

### 5.2 `web-design-guidelines`（191 行最新指南对照）

- **通过/已有**：使用 `<button>`/`<a>`/`<Link>` 语义（页面跳转用 React Router Link）；表单控件具 `aria-label`/label（120 处）；无 `dangerouslySetInnerHTML`/`onPaste preventDefault`/`transition: all`/`outline: none`/`user-scalable=no`；无图片资源因此无 img 缺尺寸/alt 问题；无深色模式强制；无 `autoFocus` 滥用；日期时间使用 `Intl.DateTimeFormat`；无浏览器拼接大规模 CSV（导出多数经 BFF）。
- **待修正/建议**：
  - `prefers-reduced-motion` 未处理；`scroll-margin-top` 未设置；`tabular-nums`/`text-wrap` 未使用；原始标识未 `translate="no"`。
  - `autoComplete` 与 `name` 属性扫描均为 0（152 Input / 9 Select / 12 TextArea），内部表单建议补 `name` 与合适 `autoComplete="off"`/`spellCheck={false}`。
  - URL 状态仅 5 页，列表/筛选/分页深链与返回恢复不足（F-09）。
  - 无未保存离开提醒（F-10）；危险操作仅部分确认，其他写操作建议确认弹窗或 undo。
  - 触控/滚动细节（`touch-action: manipulation`、`overscroll-behavior`、safe-area）当前主要桌面场景，可作为低优先级改进；`<select>` 已显式设置部分 color/background 但需 Windows 暗色系统主题复核。

## 6. 自动化与动态验证证据

| 检查项 | 命令/方式 | 结果 | 备注 |
|---|---|---|---|
| Lint | `cd frontend && pnpm lint` | PASS | 0 error/warning（`--max-warnings 0`） |
| Typecheck | `pnpm typecheck` | PASS | 在 `pnpm gen:api` 刷新生成类型后 PASS |
| 单元测试 | `pnpm test -- --run` | PASS | 27 files / 160 tests，40.6s（首次）/66.6s（刷新生成后）；stderr 有 AntD 废弃告警（F-13） |
| 生产构建 | `pnpm build` | PASS | 1.13s/679ms，dist 生成 |
| OpenAPI 类型漂移 | 快照后 `pnpm gen:api` + `diff -ru` | 发现 122 行差异；刷新后 PASS | 差异仅 `configs.d.ts`/`lists.d.ts`；生成物不入库（F-19）；刷新后 typecheck/test 通过 |
| Playwright 全量 states/axe/security/ops | `cd frontend && pnpm test:e2e:states -- --workers=2` | PASS | **101 passed / 0 failures**（1.4m）；`junit.xml` 101/0；覆盖 9 个 fixture 五态/axe + 安全/运营页面（F-16） |
| 形态 D 真实浏览器走查 | Playwright + admin OIDC 登录，遍历 18 业务路由 | 18/18 打开；JS 错误 0；1280 无横向溢出；640 `/models` 溢出 679/640；4 页面 404 因 F-20；locale 切换后 `lang`/title 未变 | 截图 10 张（5 页×2 视口）在 `.artifacts/frontend-audit/shots/`；SSE 导航 `ERR_ABORTED` 属预期 |
| Lighthouse（登录页） | `npx lighthouse https://10.8.9.139/` 桌面 + 默认移动模拟 | 桌面 Performance 96 / A11y 100 / Best Practices 96 / SEO 82；LCP 1.4s、TBT 0、CLS 0；移动 Performance 66 / LCP 7.2s / TBT 410ms | 仅登录页；控制台有预期 401（未登录会话探测）；unused JS 515KiB；未登录后页面 Lighthouse |
| 登录后关键页 Performance 条目 | Playwright 本地非节流采样（overview/devices/alerts/runtime） | LCP 112-208ms、CLS 0、DCL 27-46ms、资源 17-25 个 | 本地同机参考值，不等于办公网络/Lighthouse |
| 依赖漏洞 | `pnpm audit --prod --audit-level high` | 无已知漏洞 | 手工执行；未纳入 CI（F-14） |
| 静态安全/规范扫描 | Python/grep 扫描 `frontend/src` | `dangerouslySetInnerHTML`/`innerHTML`/`eval`/`new Function`/`console.*`=0；localStorage 仅语言/时区；无 ErrorBoundary/beforeunload/useBlocker/clipboard/RUM/防抖/媒体查询/reduced-motion/relative-time | 详见各发现证据 |

### 6.1 未验证边界

1. `pnpm test:e2e:journey` 与 `bash tests/e2e/oidc-login.sh` 本轮未重跑完整脚本（需要隔离主链/Keycloak 启动）；仓库已有历史产物 `frontend/.artifacts/web/journey/junit.xml`（6 tests / 0 failures，2026-12-26）与 `oidc/junit.xml`（2 tests / 0 failures）；本轮通过形态 D 测试 OIDC IdP 完成真实浏览器 admin 登录验证（session 200），但不等同于完整脚本重跑。
2. 浏览器兼容矩阵（Firefox ESR、Safari 最近两个大版本、Edge、Chrome 最近两个大版本）未执行；Playwright 全部配置仅 Chromium。
3. 登录后页面未做 Lighthouse 审计（仅登录页）；目标办公网络/生产目标环境性能、真实键盘/屏幕阅读器手工走查、200% 浏览器实际缩放未完整执行（已用 640×360 视口代理并标注）。
4. 目标生产环境真实企业 IdP、目标代理 SSE 长连接/M6-08 验收不在本轮范围。
5. 本地形态 D 数据面缺少 `LISTS_ENABLED` 等开关导致 404（F-20），因此本轮无法验证名单/自治/数据源/审计归档页面的完整数据态；前端代码/契约静态与 mock 测试仍已审查。

## 7. 整改路线图（仅建议，不在本轮实施）

| 批次 | 目标 | 覆盖发现 | 主要涉及文件/动作 | 验收建议 |
|---|---|---|---|---|
| 第一批（P1/MUST，建议优先） | 消除门禁阻断与基础可访问性/可靠性缺口 | F-01（先决策 ADR）、F-02、F-03、F-04、F-05、F-06、F-07 | `main.tsx`/`App.tsx`/`PortalLayout.tsx`/`AppearanceContext.tsx`/`AsyncStates.tsx`/`bffClient.ts`/`vite.config.ts`/`index.html`/Nginx；新增 `PageErrorBoundary`、`ApiErrorNotice`、RUM/trace 适配器；同步规范/设计/playbook/ADR 与 axe 2.2 测试 | `pnpm lint/typecheck/test/build`、包体预算脚本、axe WCAG 2.2、640×360/200% 缩放测试、Playwright OIDC/关键页面、ADR 评审记录 |
| 第二批（P2/MUST/SHOULD） | 补齐平台骨架与交互规范 | F-08、F-09、F-10、F-11、F-12、F-13、F-14、F-15、F-16、F-17、F-20 | `PortalLayout.tsx`、共享 `DataTable`/筛选 hook/确认/差异/离开拦截组件、`useRealtimeEvents.ts`、AntD API 迁移、Playwright fixtures/axe 全页面覆盖、Nginx/CI/release 流水线、`data-plane.env.example`/runbook | 全页面 states/axe、视觉回归基线、多浏览器矩阵、`pnpm audit` CI、Lighthouse/包体门禁、形态 D 全功能 200 验证 |
| 第三批（P3/MAY） | 代码可维护性与体验打磨 | F-18、F-19 | 拆分 `bffClient.ts`、按域拆英文词典/测试桩、清理未引用导出、`can` 签名/范围决策、local 类型生成前置 | 代码评审、单测与构建、类型生成漂移检查、文档更新 |
| 环境项（非前端代码） | 修正形态 D 生产功能开关与文档 | F-20 | `/etc/tcgp/data-plane.env`（或 `data-plane.env.example`/runbook）启用 `LISTS_ENABLED=true`、`AUTONOMY_ENABLED=true`、`DATASOURCE_ENABLED=true`、`AUDIT_ARCHIVE_ENABLED=true`；前端统一 404 错误提示（并入 F-05） | `validate-compose-prod.sh`、形态 D 启动后 4 个页面 200、无控制台 404、Playwright live 走查 |

## 8. 复核清单与残余风险

- [x] STD-FE-001 §2–§12 与附录 A 全部条款均有结论，无空白条款。
- [x] 每个发现均标注条款、等级（MUST/SHOULD/MAY）、严重度（P0–P3）、证据（文件:行号/命令/实测）、复现方式与建议；F-01 已标注需 ADR。
- [x] 调用 `frontend-skill` 与 `web-design-guidelines`，报告记录应用原则、指南获取（191 行）与限制。
- [x] 自动化基线、Playwright 全量 states、Lighthouse 登录页、真实形态 D 18 路由走查证据均已记录；未验证边界明确列出。
- [x] 本轮未修改业务源码、契约、数据库或部署配置；新增文件仅为本审查报告（及被 `.gitignore` 忽略的临时生成/截图）。
- [x] 本报告列出的 P1/P2/P3 整改项已按第 9 节实施并完成自动化复验；残余风险与不适用边界见第 9 节说明。
- [ ] 目标生产环境（M6-08）浏览器矩阵、企业 IdP、真实代理 SSE 长连接与生产容量/Lighthouse 仍为残余风险，不能以本轮本地结果替代生产验收。

---

**审查执行人**：开发者（AI 辅助）
**审查日期**：2026-12-27
**报告状态**：已发布（只读审查结论，不包含业务源码修改）

## 9. 整改实施状态（2026-12-27）

| ID | 状态 | 实施摘要 | 主要证据 |
|---|---|---|---|
| F-01 | 已关闭 | 新增 ADR-0017 批准 React 19.3.1 / Ant Design 6.7.4 / Vite 8.4.5 / Vitest 5.1.2；同步 STD-FE-001、system-design、playbook、CONTRIBUTING、ADR 索引；依赖精确固定 | `docs/adr/0017-frontend-stack-upgrade.md`、`规范/前端设计最佳实践规范.md` V1.2、`python3 scripts/check_docs.py` PASS |
| F-02 | 已关闭 | 新增 `PageErrorBoundary` 包裹全部懒加载路由，展示 traceId 复制、重试与返回首页，不上报/展示堆栈或内部地址；Vitest 与 Playwright 懒加载故障注入覆盖 | `frontend/src/shared/components/PageErrorBoundary.tsx`、`PageErrorBoundary.test.tsx`、`tests/web/states/error-boundary.spec.ts` |
| F-03 | 已关闭 | 轻量 `LoadingState` 拆分首屏依赖；移除 v5-patch；首屏预加载 JS+CSS gzip 316.5KB → 约 262KB；新增 `pnpm size:check`（首屏 ≤300KB、单路由 ≤150KB、回退 >10% 阻断）并接入 CI/发布/夜间流水线 | `frontend/scripts/check-bundle-size.mjs`、`frontend/bundle-budget.json`、`.github/workflows/ci.yml`、`release.yml`、`frontend-nightly.yml` |
| F-04 | 已关闭 | 新增轻量 RUM/trace 模块：BFF 出站注入 `X-Trace-Id` 与 W3C `traceparent`；页面/API/Web Vitals/JS 异常有界缓冲，字段经 URL/IP/MAC/邮箱/路径/长哈希脱敏，不含 L3 明文；支持 `VITE_RUM_ENDPOINT` sendBeacon 上报 | `frontend/src/shared/observability/rum.ts`、`rum.test.ts`、`bffClient.ts` |
| F-05 | 已关闭 | 新增统一 `ApiErrorNotice`（错误码、原因、下一步、traceId 复制按钮、aria-live、禁止堆栈/内部地址），接入 `AsyncPage` 错误/超时态及登录、审批、告警、联邦、规则、名单、策略、模型等 mutation/查询错误 | `frontend/src/shared/components/ApiErrorNotice.tsx`、`ApiErrorNotice.test.tsx`、`AsyncStates.tsx` |
| F-06 | 已关闭 | `AppearanceContext` 在语言/品牌/文案变化时同步 `documentElement.lang`、`dir` 与 `document.title`，含 Vitest 断言 | `AppearanceContext.tsx`、`PortalLayout.test.tsx` |
| F-07 | 已关闭 | axe 基线升级为 WCAG 2.2 AA 并覆盖全部业务页面中英文；新增 640×360（200% 缩放代理）全页面无横向溢出、抽屉导航、键盘跳转、焦点可见、reduced-motion、tabular-nums、scroll-margin 测试；头部/内容响应式与折叠侧栏 | `tests/web/axe/accessibility.spec.ts`、`tests/web/accessibility/responsive.spec.ts`、`index.css`、`PortalLayout.tsx` |
| F-08 | 已关闭 | 头部新增全局搜索（`/` 快捷键、页面跳转/设备关键字查询）、带未闭环 Badge 的告警入口、帮助菜单（runbook/审计/快捷键）、用户菜单（语言、时区、会话信息、刷新/退出） | `PortalLayout.tsx`、`PortalLayout.test.tsx`、`portal-customization.spec.ts` |
| F-09 | 已关闭 | `DataTable` 支持列显隐/顺序/固定列/排序/行选择与批量提示/游标分页/虚拟滚动/每页条数；新增 URL 查询状态 hook 覆盖策略/名单/配置/模型等页面，审计关键字防抖；技术债说明：剩余页面筛选器为只读/无筛选状态，保存视图栏已全局提供 | `DataTable.tsx`、`DataTable.test.tsx`、`useUrlQueryState.ts`、`SavedViewBar.tsx`、`PoliciesPage/ListsPage/ConfigsPage/ModelsPage/AuditQueryPage` |
| F-10 | 已关闭 | 新增 `useUnsavedChanges`（beforeunload + 站内链接拦截）、`confirmDanger`（影响范围/不可逆/审计提示/可选必填原因）、`DiffView`、`AuditHint`；应用于规则发布/停用/回滚、配置发布/回滚、策略保存/回滚、名单导入/解封/撤销/轮换/回收、自治冲突确认等 | `DangerConfirm.tsx`、`DiffView.tsx`、`AuditHint.tsx`、`useUnsavedChanges.ts`、`SharedEnhancements.test.tsx` |
| F-11 | 已关闭 | i18n 测试扩展为单/双/模板字面量 `tr()` 扫描、`localized()` 源文案扫描、中英门户词典键集对齐、`t()` 静态键与动态前缀检查；新增数字/货币格式化函数与测试；英文业务词典拆分为 5 个分片并保留 `EN_TEXT` 导出 | `i18n.test.ts`、`format.ts`、`format.test.ts`、`messages-en-part1..5.ts` |
| F-12 | 已关闭 | SSE `onFallback` 同步刷新 nodes；重连携带 `Last-Event-ID`；显示实时状态标签、事件数与最近事件时间；扩展单测覆盖续传 | `useRealtimeEvents.ts`、`useRealtimeEvents.test.ts`、`PortalLayout.tsx` |
| F-13 | 已关闭 | 移除 `@ant-design/v5-patch-for-react-19`；全量迁移 `Space orientation`、`Alert title`、`App.useApp()` 动态 `modal`；修复 `Descriptions` span 列告警；单测阶段检测到 `[antd:` 告警即失败（当前 0 告警） | `main.tsx`、`package.json`、`pnpm-lock.yaml`、`setupTests.ts`、全局 TSX 迁移 |
| F-14 | 已关闭（浏览器矩阵与视觉基线纳入夜间工作流） | 新增视觉回归测试与基线、Playwright 跨浏览器矩阵配置（Chromium/Firefox/WebKit）、`frontend-nightly.yml`；CI verify、发布 `publish-frontend` 增加 `pnpm audit` 与 `size:check`；状态产物全量重跑记录在验收章节 | `tests/web/visual/**`、`playwright.matrix.config.ts`、`playwright.visual.config.ts`、`.github/workflows/ci.yml`、`release.yml`、`frontend-nightly.yml` |
| F-15 | 已关闭 | 前端 Nginx 模板新增 HSTS、COOP、CORP、Reporting-Endpoints 与 CSP `report-to`/`report-uri`（`/csp-report` POST 返回 204）；生产 sourcemap 显式关闭；依赖精确版本；新增模板单元测试 | `frontend/nginx/default.conf.template`、`vite.config.ts`、`scripts/release/test_frontend_headers.py` |
| F-16 | 已关闭 | `PAGE_FIXTURES` 扩展至全部 18 个业务路由，五态测试覆盖 17 个异步页；`FederationPage` 接入外层/结果区 `AsyncPage` 并单独覆盖初始空态/加载态/成功/错误/403；axe 覆盖全部页面中英文 | `tests/web/fixtures.ts`、`five-states.spec.ts`、`FederationPage.tsx`、`axe/accessibility.spec.ts` |
| F-17 | 已关闭 | 头部精简为紧凑单行（品牌、搜索、数据范围、告警、帮助、实时状态、用户菜单），移除原始 UUID 显式 Tag（保留 tooltip/隐藏可访问标识），合并重复提示条，响应式 Sider 抽屉，移除 `#135200` 硬编码（改用主题令牌与暗绿色语义 token），补 reduced-motion、focus-visible、scroll-margin、tabular-nums、translate="no"、name/autoComplete 等属性 | `PortalLayout.tsx`、`AppearanceContext.tsx`、`theme.ts`、`index.css`、`DataTable.tsx`、`DangerConfirm.tsx` |
| F-18 | 已关闭 | `can(permission, scope?)` 支持可选 tenantId/regionId，跨租户/跨区域返回 false，并保留服务端最终授权边界；新增单元测试 | `PortalContext.tsx`、`PortalContext.test.tsx` |
| F-19 | 已关闭（MAY/P3；大页面拆分留作持续改进） | 删除未引用导出 `getPortalAuthMode`/`currentCsrfToken`；`lint/typecheck/test` 前自动 `gen:api`；`bffClient.ts` 按类型/核心/设备处置/治理/平台拆分为 5 个模块并由原路径统一重导出；`messages-en` 拆分 5 分片；`setupTests` 拆分 mock 后端至 `src/test/mockBackend.ts`（112 行引导）；残余仅部分业务页面与 mock 文件体量较大，建议后续随功能迭代继续拆分（不改变行为契约） | `package.json`、`scripts/gen-api.sh`、`bffClient*.ts`、`messages-en*.ts`、`setupTests.ts` |
| F-20 | 已关闭 | `data-plane.env.example` 与 runbook 增加 LISTS/AUTONOMY/DATASOURCE/AUDIT_ARCHIVE 开关与依赖说明；本地 `/etc/tcgp/data-plane.env` 启用并重建 data-plane；实测 lists/autonomy/audit-archives/datasources 直接端点均 200 | `deploy/compose/prod/data-plane.env.example`、`docs/runbook.md` V1.2、本地验证记录 |

### 9.1 最终复验证据（2026-12-27）

| 检查项 | 命令/方式 | 结果 |
|---|---|---|
| 全量门禁 | `make verify-strict` | PASS（`contract_check --strict` 26 OpenAPI / 3 Proto / 2 Event；frontend lint/typecheck/test/build/size:check/audit；control-plane 403 tests、0 failures、`BUILD SUCCESS`；data-plane `go vet`/`go test -race`/`go build`；algorithm 27 tests、覆盖率 86.17%） |
| 前端单测 | `cd frontend && pnpm vitest run` | 33 files / **192 passed**，无 `[antd:` 废弃告警；lint `--max-warnings 0`、typecheck、build 均 PASS |
| 包体预算与依赖审计 | `pnpm size:check`、`pnpm audit --prod --audit-level high` | 首屏预加载 JS+CSS gzip **263,548 B**（≤300KB）；最大路由 chunk **11,402 B**（≤150KB）；无已知漏洞 |
| Playwright 全量 states/axe/security/ops/响应式/错误边界 | `cd frontend && pnpm test:e2e:states -- --workers=2` | **189 passed / 0 failed**（3.0m）：17 个异步页五态、Federation 专项、全部 18 页中英文 WCAG 2.2 AA axe、640×360 响应式/键盘/焦点/reduced-motion、错误边界故障注入、权限/安全/运营场景 |
| 视觉回归 | `pnpm exec playwright test --config=../tests/web/playwright.visual.config.ts --workers=1` | **3 passed**（设备表格、系统设置、态势总览基线对比） |
| 形态 D 真实 OIDC 走查 | Playwright admin 登录 `https://10.8.9.139/` 后访问 `/lists`、`/autonomy`、`/datasources`、`/audit` | 4/4 页面标题渲染正常、无错误页；直接端点均 200；仅登录前 `/api/v1/auth/session` 401（未登录会话探测，预期） |
| 前端容器安全头 | `curl -I https://10.8.9.139/` | 实测包含 HSTS、COOP、CORP、`Reporting-Endpoints` 与包含 `report-to`/`report-uri` 的 CSP |
| 文档与差异检查 | `python3 scripts/check_docs.py`、`git diff --check` | 均 PASS |

> 说明：目标生产环境（M6-08）的真实企业 IdP、浏览器矩阵现场验收、长期 RUM 上报端与生产容量/Lighthouse 仍按原报告第 6.1/8 节作为残余风险保留，不以本地开发/形态 D 验证替代。
