# contracts

本目录是平台唯一的契约源。前端、数据面、算法与外部依赖方不得手写重复的 DTO。

## 布局

| 路径 | 内容 | 兼容策略 |
|---|---|---|
| `openapi/` | 控制面 REST 契约 | 同一大版本内新增字段可选、不得删除或改语义；破坏性变更升 v2 并双版本并行 |
| `openapi/components/` | 跨契约复用的公共模型（统一错误模型） | 同上，被多处引用时优先在此维护 |
| `proto/` | 数据面与控制面 gRPC 契约，路径与包名一致（如 `tcgp/health/v1/health.proto`） | 字段号不得复用；删除字段使用 `reserved`；RPC 相对 main 做 WIRE 级兼容检查 |
| `events/` | Kafka 事件 JSON Schema | 事件名带版本后缀（如 `compliance.result.v1`），结构变更升版本 |
| `rules/` | 规则 DSL JSON Schema | 作为编辑器、CI 与运行时的唯一校验源；语法变更需升 `dslVersion` 并同步规则引擎 |

当前覆盖健康检查、检测结果、处置指令三类契约以及规则 DSL，事件统一遵循 CloudEvents 1.0，设备只允许出现 `device_id_hash`。

## 校验

```bash
make contract-check          # 基础校验；检测到工具链时自动执行深度校验
make contract-check STRICT=1 # 缺少工具链即失败（CI 使用）
```

深度校验依赖：

- `openapi-spec-validator`：OpenAPI 3.x 官方规范校验，并检查 operationId 唯一性、写接口 `Idempotency-Key`、4xx 统一错误模型与 L3 字段边界。
- `buf`：`buf lint` 校验 proto3、包名与目录一致、枚举零值、字段号与保留段。
- `jsonschema`：事件 Schema 元校验、CloudEvents 必填字段、`device_id_hash` 与版本命名。

CI 在 `contracts/**` 变更时安装上述工具并以 `STRICT=1` 运行，另对 PR 执行 `buf breaking --against '.git#ref=refs/remotes/origin/main'`（WIRE 级），不兼容即阻断合并。

## 代码生成

```bash
make contract-gen   # proto-gen + frontend-gen
make proto-gen      # buf generate -> data-plane/gen
make frontend-gen   # openapi-typescript -> frontend/src/api/generated
```

- 生成物不入库：`data-plane/gen/`、`frontend/src/api/generated/` 已加入 `.gitignore`，CI 在 lint/typecheck/build 前重新生成。
- Proto 生成配置见根目录 `buf.yaml`、`buf.gen.yaml`；前端生成脚本见 `frontend/scripts/gen-api.sh`。
- 契约变更 PR 必须在模板的“契约兼容性”章节写明结论；破坏性变更需附迁移方案并升主版本。
