# Zeek/Suricata 旁路采集开发态模板

本目录提供第三方旁路采集容器（Zeek/Suricata）与 Fluent Bit 转发的**开发态编排模板**，用于本地验证旁路流量/告警经平台现有兼容适配器接入（FR-ING-05/03）。平台不托管第三方采集进程，也不把本模板作为生产部署基线；目标环境真实采集器联调、TLS 终结与性能/灾备验收统一纳入 M6 生产级验收。

## 使用方式（仅开发/本地）

1. 启动主开发依赖并创建 `tcgp-dev` 网络（`deploy/compose/docker-compose.dev.yml`），确认数据面已启用 `webhook` 适配器（设置 `INGEST_WEBHOOK_ADDR` 与 `INGEST_WEBHOOK_TOKEN`，见 `docs/dev-verification-records.md` §4.43）。
2. 在宿主网络具备抓包权限的开发主机上执行：

```bash
TCGP_INGEST_TOKEN=<webhook token> \
TCGP_INGEST_HOST=data-plane \
TCGP_INGEST_PORT=8081 \
TCGP_INGEST_PATH=/api/v1/ingest/webhook \
docker compose -f deploy/compose/sidecar/zeek-suricata.dev.yml up -d
```

3. Zeek 当前日志写入 `zeek-logs` 卷 `/var/log/zeek/current/*.log`，Suricata 告警写入 `suricata-logs` 卷 `/var/log/suricata/eve.json`，由 `fluent-bit.conf` 以 JSON 读取并经 HTTP（Webhook）转发至平台数据面；如改用 Fluentd Forward、Beats/Filebeat 或 Prometheus 等通道，可替换 `fluent-bit.conf` 的 `[OUTPUT]` 为目标适配器（见 `docs/dev-verification-records.md` §4.50–§4.54）。

## 约束与边界

- 仅用于开发与本地验证：镜像标签为开发态固定版本，使用前按组织镜像基线确认并替换；禁止使用 `latest`。
- 抓包依赖 `network_mode: host` 与 `NET_RAW`/`NET_ADMIN` 能力，仅在隔离的开发主机使用；生产环境权限、SELinux/AppArmor、采集器版本与容器编排由目标环境统一评审。
- Webhook 令牌仅通过环境变量/Secret 注入，禁止写入本模板、日志或仓库；本模板不保存任何真实凭据。
- 旁路采集器与平台之间的 TLS/mTLS、凭据轮换、真实流量与高并发长稳联调归 M6 生产级验收。
