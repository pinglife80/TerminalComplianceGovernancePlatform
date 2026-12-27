# 数据库迁移回滚脚本

本目录保存破坏性迁移（DROP/TRUNCATE/改类型/加 NOT NULL）的人工执行回滚 SQL 或 `IRREVERSIBLE` 恢复说明，对应 `规范/数据库设计与迁移最佳实践规范.md` §11、`docs/playbook.md` §10 与 NFR-MNT-03/G-16。

- 回滚脚本不进入 Flyway 迁移目录，不随应用自动执行；执行前必须完成备份、校验数据长度/约束并记录变更单与执行人。
- 每个破坏性迁移必须在 PR 的“回滚方案”写明本目录对应文件或 `IRREVERSIBLE` 理由与恢复方式。
- 迁移均为 forward-only；应用回滚优先使用前向兼容与镜像版本切换。

## 已登记回滚脚本

| 数据库 | 迁移 | 回滚脚本 | 说明 |
|---|---|---|---|
| data-plane | `V9__action_approval.sql` | `deploy/rollback/data-plane/V9__action_approval.down.sql` | `approved_by` 类型由 varchar(128) 扩为 text，回滚需先校验长度，超长数据不可降级（IRREVERSIBLE） |
| data-plane | `V11__hmac_salt_rotation.sql` | 不适用（仅新增可空列，前向兼容） | 删除过渡列另见 `data-plane/migrations-contract/` contract 发布计划 |
