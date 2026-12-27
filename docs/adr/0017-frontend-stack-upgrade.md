# ADR-0017 前端技术栈升级批准（React 19 / Ant Design 6 / Vite 8）

| 项 | 内容 |
|---|---|
| 文档编号 | ADR-0017 |
| 版本 | V1.0 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0；[前端设计最佳实践规范.md](../../规范/前端设计最佳实践规范.md) V1.2 |
| 归口人 | 架构组 |
| 作者 | 架构组 |
| 评审人 | 自审 + AI 复核（2026-12-27） |
| 发布日期 | 2026-12-27 |
| 关联文档 | [frontend-design-audit-2026-12-27.md](../frontend-design-audit-2026-12-27.md)；[system-design.md](../design/system-design.md)；[playbook.md](../playbook.md)；[CONTRIBUTING.md](../../CONTRIBUTING.md) |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-27 | 首次发布：批准前端实际技术栈 React 19.3.1 / Ant Design 6.7.4 / Vite 8.4.5 / Vitest 5.1.2，并同步规范、设计、playbook 与开发约定 | 架构组 | 前端技术基线 |

## 背景

2026-12-27 前端设计全面审查（F-01/F-13）发现：`frontend/package.json` 与 `pnpm-lock.yaml` 实际使用 React 19.3.1、Ant Design 6.7.4、Vite 8.4.5、Vitest 5.1.2、TypeScript 5.9.3，但 STD-FE-001、系统设计 V1.4、playbook V2.0 与 CONTRIBUTING 仍写 React 18 / Ant Design 5，且无对应 ADR；`frontend/src/main.tsx` 仍导入 `@ant-design/v5-patch-for-react-19` 兼容垫片，AntD 6 废弃 API（`Space direction`、`Alert message`）产生大量运行期告警。

已完成的验证事实：

- 应用在 React 19 + Ant Design 6 + Vite 8 上现有 191 项单元测试（含 i18n、a11y、错误边界、RUM）与生产构建通过；
- 移除 v5-patch 并迁移至 `Space orientation`、`Alert title`、动态 `Modal`/`message` 后，单元测试无 AntD 废弃告警；
- 首屏预加载 JS+CSS gzip 已从 316.5KB 降至约 262KB（≤300KB 预算），单路由 chunk 最大约 11.4KB（≤150KB）。

## 选项

1. **选项 A（采用）：新增 ADR 批准实际技术栈升级，并同步规范/设计/playbook/CONTRIBUTING**；
   - 移除 `@ant-design/v5-patch-for-react-19` 与废弃 API；
   - 将 AntD 6 的 `Space orientation`、`Alert title` 与 `App.useApp()` 动态实例作为统一写法；
   - 以 `pnpm size:check` 与 CI 门禁固化首屏/路由包体预算。
2. **选项 B（未采用）：恢复到 React 18 + Ant Design 5 文档基线**；
   - 需要整体降级依赖、回退 OpenAPI 类型/组件 API 与大量页面代码，且失去 AntD 6 与 Vite 8 的维护/性能收益；
   - 与现有锁文件与已验证基线冲突，回归成本与风险显著更高。
3. **选项 C（未采用）：仅保留实现、不补 ADR 与文档同步**；
   - 违反 STD-DOC-001 可追溯性与 STD-FE-001 §2/§6 的唯一事实源要求，后续依赖升级、安全评估与评审缺少批准基线。

## 决策

1. **批准实际技术栈**：门户前端基线固定为 React 19.3.1、React DOM 19.3.1、Ant Design 6.7.4、Vite 8.4.5、Vitest 5.1.2、TypeScript 5.9.3、React Router 7.18.8、TanStack Query 5.108.9，依赖版本在 `frontend/package.json` 精确固定并以 `pnpm-lock.yaml` 锁定。
2. **移除兼容垫片与废弃 API**：删除 `@ant-design/v5-patch-for-react-19`；统一使用 `Space orientation`、`Alert title`、`App.useApp()` 的 `modal`/`message` 实例；单测阶段检测到 `[antd:` 运行期告警即失败。
3. **同步事实源文档**：更新 STD-FE-001 §2/§5.1/§6 技术栈与 §7 安全头要求；更新系统设计 §5 技术选型表、playbook 项目配置/目录/前端约定与 CONTRIBUTING 项目配置，全部指向本 ADR。
4. **安全与兼容边界不变**：前端只调用 BFF、不直连领域服务；OIDC/CSRF/幂等/L3 默认脱敏与服务端授权边界不变；新增前端安全头（HSTS/COOP/CORP/CSP report-to）与轻量 RUM/trace 透传按 STD-FE-001 §7/§11 执行。

## 后果

- 正面：规范、设计、playbook、CONTRIBUTING 与实际依赖基线一致，具备唯一批准依据；运行期 AntD 废弃告警清零；首屏包体满足 300KB 预算。
- 代价/约束：后续升级 React/AntD/Vite 大版本仍须新增 ADR；前端依赖以精确版本维护，升级需同步锁文件与门禁验证；Node 22 与 pnpm 9 为构建基线。
- 残余风险：跨浏览器视觉基线由夜间工作流（Chromium/Firefox/WebKit）持续验证；目标生产环境浏览器矩阵与真实企业 IdP 现场验收仍归 M6。
