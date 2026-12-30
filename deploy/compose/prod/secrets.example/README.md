# 生产 Compose Secret 文件模板（形态 D）

> 本目录仅说明 secret 文件要求，不包含真实凭证。实际文件放在 `TCGP_SECRETS_DIR`（默认 `deploy/compose/prod/secrets/`，已被 `.gitignore` 忽略）或 `/etc/tcgp/secrets`。宿主机目录权限应为 `0700`；Docker Compose 文件形式的 secret 会按宿主机文件权限挂载到容器，而控制面（UID 10001）、网关（UID 101）与数据面（nonroot）均以非 root 运行，因此目录内 secret 文件需设为 `0644` 以保证容器可读，`0600` 会导致容器读取 `/run/secrets/*` 时 `Permission denied`。禁止提交到 Git、Issue、日志或镜像。

## 必需文件

| 文件 | 用途 | 要求 |
|---|---|---|
| `postgres_admin_password` | PostgreSQL 管理员初始化与备份 | 随机强口令，至少 16 字符 |
| `db_migrate_password` | `tcgp_migrate` 迁移角色 | 随机强口令，至少 16 字符，且不同于应用口令 |
| `db_app_password` | `tcgp_app` 应用角色/控制面注入 | 随机强口令，至少 16 字符；与 `data-plane.env` 的 `POSTGRES_DSN` 口令一致 |
| `oidc_client_secret` | OIDC client secret | 生产一键部署要求 `AUTH_OIDC_ENABLED=true`，该文件必须非空并填写企业 IdP 颁发的真实 secret；仅未启用 OIDC 的历史部署可为空 |
| `break_glass_credential` | break-glass 应急账号 PBKDF2 校验器 | 仅在 `BREAK_GLASS_ENABLED=true` 时必需；由 Vault/KMS/Secret 生成并挂载，JSON 含 `accountId/salt/verifier/iterations`，禁止明文口令、禁止写入仓库/日志；未启用时可创建空文件 |
| `tls_cert` / `tls_key` | 网关 HTTPS 证书与私钥 | 真实证书或内部 CA 签发；禁止提交私钥 |
| `syslog_tls_cert` / `syslog_tls_key` | 数据面 Syslog TLS 服务端证书与私钥 | 设备信任的证书或内部 CA 签发；禁止明文 Syslog |
| `vault_token` | Vault Transit KMS 短期令牌（通过 `L3_VAULT_TOKEN_FILE` 挂载读取） | 由企业 Vault/Secret 系统按最小权限签发并定期轮换；禁止写入 env 模板、仓库或日志 |
| `detection_identity_pepper` | 数据面身份派生 pepper（`DETECTION_IDENTITY_PEPPER`） | 至少 32 字节随机值（建议 `openssl rand -hex 32`），独立于 HMAC 主密钥；D 形态 one-stop 渲染 `data-plane.env` 时读取该文件，禁止写入 profile/仓库/日志 |
| `internal_mtls_ca` | 控制面内部 mTLS 客户端 CA 证书 | 内部 CA 公钥证书（PEM）；用于签发控制面服务端与数据面客户端证书 |
| `internal_control_plane_cert` / `internal_control_plane_key` | 控制面内部 mTLS 服务端证书与私钥 | 由 `internal_mtls_ca` 签发，SAN 至少包含 `control-plane`；禁止提交私钥 |
| `internal_data_plane_cert` / `internal_data_plane_key` | 数据面调用控制面的 mTLS 客户端证书与私钥 | 由 `internal_mtls_ca` 签发，EKU 为 clientAuth；禁止提交私钥 |
| `control_plane_api_key` | 数据面机器身份 API Key（`X-Api-Key`） | 由控制面按租户/区域签发并绑定角色 scope，`tcgp_ak_` 前缀；默认 180 天轮换，禁止提交仓库或日志 |
| `kafka_tls_ca` | Kafka TLS CA 证书（SASL_SSL 服务端校验） | 企业 Kafka CA 公钥证书（PEM）；D/E 拆分区域与 A/B/C/E 生产副本必需；D `all` 内置 Kafka 明文例外可不提供 |
| `kafka_sasl_password` | Kafka SASL 口令（SCRAM-SHA-256/512） | 至少 8 字节随机值；由企业 Kafka/密钥系统签发并定期轮换；禁止写入 profile/env 模板/仓库/日志；生产 `--apply-secrets` 映射为 Secret 键 `KAFKA_SASL_PASSWORD` |

## 初始化示例（仅在受控主机执行）

```bash
install -d -m 700 /etc/tcgp/secrets /etc/tcgp/rules
install -d -m 750 /etc/tcgp

# 数据库口令：生产建议由 Vault/KMS 或企业密钥系统生成并注入；
# db_app_password 使用 hex 以便安全写入 POSTGRES_DSN（避免 URL 保留字符问题）
openssl rand -hex 32 > /etc/tcgp/secrets/postgres_admin_password
openssl rand -hex 32 > /etc/tcgp/secrets/db_migrate_password
openssl rand -hex 32 > /etc/tcgp/secrets/db_app_password
# 数据面身份派生 pepper：至少 32 字节，独立于 HMAC 主密钥
openssl rand -hex 32 > /etc/tcgp/secrets/detection_identity_pepper
# Kafka SASL 口令（生产跨节点必需；CA 证书由企业 Kafka 提供 kafka_tls_ca）
openssl rand -hex 24 > /etc/tcgp/secrets/kafka_sasl_password
# OIDC client secret：生产一键部署要求非空；从企业 IdP 受控写入真实 secret（示例占位，勿提交仓库）
printf '%s' '<oidc-client-secret>' > /etc/tcgp/secrets/oidc_client_secret
install -m 644 /dev/null /etc/tcgp/secrets/break_glass_credential
install -m 644 /dev/null /etc/tcgp/secrets/vault_token

# 启用 break-glass 时在受控终端生成 PBKDF2-SHA256 校验器（不保存明文口令；口令只在内存/输入过程）：
# python3 - <<'PY'
# import hashlib, os, base64, json, getpass
# salt = os.urandom(16)
# password = getpass.getpass("break-glass password: ").encode()
# verifier = hashlib.pbkdf2_hmac("sha256", password, salt, 210000, dklen=32)
# open("/etc/tcgp/secrets/break_glass_credential", "w").write(json.dumps({
#   "accountId": "break-glass", "salt": base64.b64encode(salt).decode(),
#   "verifier": base64.b64encode(verifier).decode(), "iterations": 210000}))
# PY
# chmod 644 /etc/tcgp/secrets/break_glass_credential

# 证书：真实环境使用企业 CA/ACME；以下自签命令仅用于隔离本地测试，不得用于正式生产
openssl req -x509 -newkey rsa:2048 -nodes -days 365 \
  -subj "/CN=tcgp.local" \
  -keyout /etc/tcgp/secrets/tls_key -out /etc/tcgp/secrets/tls_cert
openssl req -x509 -newkey rsa:2048 -nodes -days 365 \
  -subj "/CN=syslog.tcgp.local" \
  -keyout /etc/tcgp/secrets/syslog_tls_key -out /etc/tcgp/secrets/syslog_tls_cert

# 内部服务 mTLS（FR-GOV-03/NFR-SEC-01）：控制面独立端口要求客户端证书；
# 以下为内部 CA + 服务端/客户端证书示例，正式环境使用企业 PKI/ACME 并按周期轮换。
openssl req -x509 -newkey rsa:2048 -nodes -days 3650 \
  -subj "/CN=tcgp-internal-ca" \
  -keyout /run/tcgp-internal-ca.key -out /etc/tcgp/secrets/internal_mtls_ca
printf 'subjectAltName=DNS:control-plane\nbasicConstraints=CA:FALSE\nkeyUsage=digitalSignature,keyEncipherment\nextendedKeyUsage=serverAuth\n' > /run/server.ext
openssl req -newkey rsa:2048 -nodes -subj "/CN=control-plane" \
  -keyout /etc/tcgp/secrets/internal_control_plane_key -out /run/server.csr
openssl x509 -req -days 365 -in /run/server.csr \
  -CA /etc/tcgp/secrets/internal_mtls_ca -CAkey /run/tcgp-internal-ca.key -CAcreateserial \
  -extfile /run/server.ext -out /etc/tcgp/secrets/internal_control_plane_cert
printf 'basicConstraints=CA:FALSE\nkeyUsage=digitalSignature\nextendedKeyUsage=clientAuth\n' > /run/client.ext
openssl req -newkey rsa:2048 -nodes -subj "/CN=data-plane" \
  -keyout /etc/tcgp/secrets/internal_data_plane_key -out /run/client.csr
openssl x509 -req -days 365 -in /run/client.csr \
  -CA /etc/tcgp/secrets/internal_mtls_ca -CAkey /run/tcgp-internal-ca.key -CAcreateserial \
  -extfile /run/client.ext -out /etc/tcgp/secrets/internal_data_plane_cert
rm -f /run/tcgp-internal-ca.key /run/server.ext /run/server.csr /run/client.ext /run/client.csr

# 数据面机器身份 API Key：受控流程由控制面 POST /api/v1/auth/api-keys 创建后写入 Secret（不得经 Git/日志传输）
# printf '%s\n' '<tcgp_ak_...>' > /etc/tcgp/secrets/control_plane_api_key

# 目录 0700 限制本机其他用户遍历；文件 0644 供非 root 容器读取挂载的 secret
chmod 644 /etc/tcgp/secrets/*
# 生产规则：至少一个已审批 *.json（禁止 staging/演示规则）
# cp <approved-rules>/*.json /etc/tcgp/rules/
```

> 一键部署前用 `bash scripts/release/tcgp-deploy.sh --topology D --profile /etc/tcgp/profile.env --dry-run`（同机 all）或 `--role center|region`（跨主机拆分，分别使用中心/区域 Secret 目录）校验上述文件是否齐全、格式正确（不输出内容）；完整操作见 Runbook §4.1/§4.6。目录 `0700`、文件 `0644` 是为适配非 root 容器，env/profile 文件保持 `0600`。拆分角色仅需各自角色文件（中心：DB/OIDC/TLS/内部 mTLS；区域：DB/pepper/Vault/Syslog/TLS/内部 mTLS/API Key/Kafka CA/口令）。

注意：

- `POSTGRES_DSN`（在 `data-plane.env`）中的口令必须与 `db_app_password` 一致；当前数据面二进制不支持 `*_FILE` 环境变量，因此该文件必须位于 `0700` 目录内、设为 `0644` 供非 root 容器读取，并由 Vault/密钥系统生成。
- TLS 私钥与数据库口令不得写入 `compose.env.example`、helm values、Git 或镜像；备份 secret 时单独加密保存，不与数据库备份混放。
- 生产 profile 禁止 `L3_FAKE_KMS_*`、`DEMO_MODE=true`、测试身份请求头；数据面通过 Vault Transit 适配器（M2-02）接入外部 KMS，`vault_token` 为空或 Vault 不可用时 fail-closed 退出，目标环境 Vault 配置与联调归 M6。
