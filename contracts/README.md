# contracts

本目录是平台唯一的契约源。前端、数据面、算法与外部依赖方不得手写重复的 DTO。

## 布局

| 路径 | 内容 | 兼容策略 |
|---|---|---|
| `openapi/` | 控制面 REST 契约 | 同一大版本内新增字段可选、不得删除或改语义；破坏性变更升 v2 并双版本并行 |
| `proto/` | 数据面与控制面 gRPC 契约 | 字段号不得复用；删除字段使用 `reserved` |
| `events/` | Kafka 事件 JSON Schema | 事件名带版本后缀（如 `compliance.result.v1`），结构变更升版本 |

## 校验

```bash
make contract-check
```

当前为仅依赖标准库的基础校验（OpenAPI 3.x 声明与必填段、proto3 语法与 package、事件 JSON 合法性）。M1 将引入 `openapi-spec-validator`、`buf` 与 `check-jsonschema` 做深度校验，并以本目录为唯一输入生成前后端类型。
