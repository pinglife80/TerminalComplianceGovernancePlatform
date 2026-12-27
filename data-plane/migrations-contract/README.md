# Data-plane contract migrations (deferred cleanup)

本目录保存 expand-contract 中“收缩阶段”的待发布迁移，不进入 Flyway 自动迁移目录（`data-plane/migrations/`）与 Helm 迁移 ConfigMap，直到所有区域完成 HMAC 盐轮换窗口关闭且应用版本已移除对旧过渡列的读写。

## V39 HMAC 过渡列清理计划

- 前置：所有区域 `rebuild-hmac` 达到 `updated=0/unmapped=0`，且连续发布版本已关闭 `L3_HMAC_PREVIOUS_*` 双写窗口。
- 步骤：先发布移除 `pipeline`/`query`/`device_merge`/`federation`/`hmacrebuild` 对 `*_previous` 列读写的应用版本（保留旧版本兼容回滚窗口），再按 `V39__hmac_contract_cleanup.sql` 执行收缩迁移并同步 Helm 迁移副本与 `verify_schema.sql`/`test-migrations.sh` 计数。
- 当前状态：**待发布计划（不自动执行）**，不阻塞 M6 目标环境验收；归属内部技术债，不再以“M6/后续”模糊挂起。
