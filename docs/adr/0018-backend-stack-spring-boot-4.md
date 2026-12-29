# ADR-0018 后端技术栈基线同步（Spring Boot 4.2.1）

| 项 | 内容 |
|---|---|
| 文档编号 | ADR-0018 |
| 版本 | V1.1 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.4；[后端代码编写最佳实践规范.md](../../规范/后端代码编写最佳实践规范.md) V1.2 |
| 归口人 | 架构组 |
| 作者 | 架构组 |
| 评审人 | 自审 + AI 复核（2026-12-29） |
| 发布日期 | 2026-12-29 |
| 关联文档 | [system-design.md](../design/system-design.md)；[playbook.md](../playbook.md)；[CONTRIBUTING.md](../../CONTRIBUTING.md)；[ADR-0017](0017-frontend-stack-upgrade.md) |
| 状态说明 | accepted（2026-12-29 文档全量复审整改） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-29 | 首次发布：批准控制面实际技术栈 Java 17 + Spring Boot 4.2.1，并同步系统设计、playbook、后端规范与开发约定 | 架构组 | 后端技术基线 |
| V1.1 | 2026-12-29 | 同步 Maven Wrapper 入库事实（#413，Maven 3.9.11，only-script），更新构建工具边界与适用基线 playbook V2.4 | 架构组 | 后端技术基线 |

## 背景

2026-12-29 项目文档全量复审发现：`control-plane/pom.xml` 实际使用 Spring Boot 4.2.1（Java 17 不变，Maven 构建），但系统设计 V1.4 §4.5 技术选型表、`docs/playbook.md`（项目配置、目录地图、工程基线）、`CONTRIBUTING.md` 与 `规范/后端代码编写最佳实践规范.md` 仍写 Spring Boot 3.1，且无对应 ADR。该状态与 2026-12-27 前端技术栈漂移（React 19 / Ant Design 6 / Vite 8，已由 ADR-0017 批准并同步文档）同类，属于未记录的实现-文档偏差，违反 STD-DOC-001 §10 可追溯性与唯一事实源要求。

已核实的验证事实：

- `control-plane/pom.xml` 以 `spring-boot-starter-parent` 4.2.1 为基线，`java.version=17`，`mvn -B verify` 在 v0.12.0/v0.13.0/v0.13.1 发布门禁与 `make verify-strict` 中持续通过；
- 数据面 Go 1.26（构建镜像 Go 1.27）、算法 Python 3.11 与文档一致；
- 审查时仓库尚未提交 Maven Wrapper（`control-plane/mvnw` 不存在），`Makefile` 已兼容 `./mvnw` 与系统 `mvn`，不构成技术栈差异；后续已按 #413 入库（Maven 3.9.11，only-script）。

## 选项

1. **选项 A（采用）：新增 ADR 批准实际基线并同步文档**；
   - 将系统设计 §4.5、playbook、后端规范与 CONTRIBUTING 的控制面框架统一为 Java 17 + Spring Boot 4.2.1（引用本 ADR）；
   - 保留 Java 17 与现有安全、契约、门禁边界不变。
2. **选项 B（未采用）：将控制面代码回退到 Spring Boot 3.1 以匹配文档字面**；
   - 需回退已通过发布门禁的依赖与测试基线，回归成本高且无安全/合规收益；
   - 与 v0.12.0–v0.13.1 已发布不可变制品的实际运行时不一致。
3. **选项 C（未采用）：仅修改文档不补 ADR**；
   - 大版本框架基线变更缺少批准依据，违反 STD-DOC-001 §10 与 ADR-0017 先例。

## 决策

1. **批准实际技术栈**：控制面基线固定为 Java 17 + Spring Boot 4.2.1，Maven 构建；依赖版本以 `control-plane/pom.xml` 与构建锁定为准。
2. **同步事实源文档**：更新 `docs/design/system-design.md` §4.5 技术选型表、`docs/playbook.md` 项目配置/目录地图/工程基线、`CONTRIBUTING.md` 项目配置与 `规范/后端代码编写最佳实践规范.md` §1，全部指向本 ADR。
3. **安全与兼容边界不变**：认证（OIDC/API Key/内部 mTLS）、租户/区域隔离、L3 脱敏、幂等、审计与迁移门禁不因框架版本变化而调整；发布仍须通过 `make verify-strict`、契约与迁移校验。
4. **构建工具边界**：Maven Wrapper 已按 #413 入库（Maven 3.9.11，only-script），`Makefile`、CI 与文档统一使用 `./mvnw`；wrapper 版本升级不改变本 ADR 的技术栈基线。

## 后果

- 正面：系统设计、playbook、规范与 CONTRIBUTING 的控制面技术栈与 `pom.xml` 及已发布制品一致，具备唯一批准依据。
- 代价/约束：后续 Spring Boot 大版本升级须新增 ADR 并同步相关文档；后端依赖升级仍需通过既有漏洞与回归门禁。
- 残余风险：Spring Boot 4.x 生态兼容性由现有 `mvn -B verify`、契约测试与发布门禁持续验证；目标生产环境 JDK/运行时现场核对仍属交付移交内容。
