# 系统运维管理手册补充：本地 Compose 控制面/数据面拆分模拟与验证

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-RB-002 |
| 版本 | V1.1 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.4 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-31） |
| 发布日期 | 2026-12-31 |
| 关联文档 | [runbook.md](runbook.md)；[deployment-topologies.md](deployment-topologies.md)；[ADR-0019 五形态控制面/数据面分离](adr/0019-distributed-plane-split-all-topologies.md)；[Compose 生产模板说明](../deploy/compose/prod/secrets.example/README.md) |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-31 | 首次发布：固化本地 Docker Compose 模拟 D 形态控制面/数据面拆分部署、证书/跨平面验证、Kafka SASL_SSL/SCRAM-SHA-256 真实握手、内部 API Key 业务链路与清理流程 | 开发者 | 运维手册补充 |
| V1.1 | 2026-12-31 | 同步 Runbook V4.6 章节重构：更新 §4.1.7/§4.1.8/§4.2.7/§4.6 引用到 §4.1.3/§4.2.1/§4.3.1–§4.3.3 | 开发者 | 运维手册补充 |

## 1. 目的与范围

- **目的**：提供一份可复用、可重复执行的操作手册，在单台开发/测试主机上用 Docker Compose 模拟 D 形态 `--role center|region` 拆分部署，并完成跨平面可达性、证书、Kafka TLS/SASL 与区域→中心内部业务链路验证。
- **适用范围**：本地开发/验证环境；操作对象为仓库中的 [docker-compose.prod-center.yml](../deploy/compose/docker-compose.prod-center.yml)、[docker-compose.prod-region.yml](../deploy/compose/docker-compose.prod-region.yml) 与 `scripts/release/tcgp-deploy.sh` 渲染产物。
- **不适用范围**：本手册不替代目标环境多主机部署、HA/灾备、容量/SLO、企业 IdP/KMS 现场联调、D/E 逐环境风险接受与 M6 现场验收；本手册中的临时 override、端口替代与直接数据库注册 API Key 仅用于本地模拟，不得复制到生产环境。
- **安全边界**：所有证书、私钥、口令与 API Key 只写入本机临时目录（建议 `/tmp` 或受控本地目录；秘密目录 `0700`，容器挂载的 Secret 文件按 Runbook §4.1.3/§4.2.1 使用 `0644` 以适配非 root 容器，CA 私钥/环境文件使用 `0600`），禁止提交仓库、写入文档、日志或命令行参数。

## 2. 规范性引用

- [系统运维管理手册（Runbook）](runbook.md) §3.3、§4.1、§4.3.1、§6.5
- [部署形态与环境资源基线](deployment-topologies.md) §2.6、§2.9
- [ADR-0019：五形态支持控制面/数据面分离部署](adr/0019-distributed-plane-split-all-topologies.md)
- [工程指南](playbook.md) §7、§11、§14
- `规范/项目部署运维最佳实践规范.md`、`规范/项目文档编写管理最佳实践规范.md`

## 3. 术语与缩略语

| 术语 | 定义 |
|---|---|
| 中心平面 | 运行 `control-plane`、`frontend`、中心 PostgreSQL 与中心内部 mTLS 入口的控制面部署单元 |
| 区域平面 | 运行 `data-plane`、区域网关、区域 PostgreSQL、区域 Syslog TLS 入口与 Kafka 客户端的部署单元 |
| 跨平面 | 中心→区域 HTTPS `DATA_PLANE_URL` 与区域→中心内部 mTLS `INTERNAL_CONTROL_PLANE_URL` 两个方向 |
| 机器身份 | 区域数据面调用中心内部接口时使用的 mTLS 客户端证书与 `X-Api-Key`（`tcgp_ak_` 前缀）组合 |
| 本地模拟网络 | 共享 Docker 网络 `tcgp-split-sim`，通过 Docker DNS 别名模拟跨节点 DNS 与跨平面路由 |

## 4. 本地模拟拓扑与端口

单台宿主机上用共享外部 Docker 网络 `tcgp-split-sim`（示例子网 `172.28.0.0/16`）模拟两个平面：

```text
              Docker network: tcgp-split-sim (172.28.0.0/16)
  ┌──────────────────────────────┐        ┌──────────────────────────────┐
  │ 中心项目 tcgp-sim-center      │        │ 区域项目 tcgp-sim-region      │
  │  control-plane ── 8443 mTLS  │◀──────▶│  data-plane ── 8443 gateway  │
  │  frontend / gateway (443)    │        │  gateway (19443→8443 本地)    │
  │  PostgreSQL TLS pg-center    │        │  PostgreSQL TLS pg-region    │
  │  alias: tcgp.internal        │        │  alias: region-data.internal │
  │  alias: control-plane-mtls   │        │  Syslog TLS 16514→6514       │
  └──────────────┬───────────────┘        └──────────────┬───────────────┘
                 │                                       │
                 └──── 共享本地 Vault / IdP / Kafka / 镜像仓库 ────┘
                         Kafka: kafka-center.internal:9093 (SASL_SSL)
```

| 项目 | 本地模拟值 | 说明 |
|---|---|---|
| 共享网络 | `tcgp-split-sim`，`172.28.0.0/16` | 两个 Compose 项目均接入；服务通过 network alias 互相解析 |
| 中心内部 mTLS DNS | `control-plane-mtls.internal` | `control-plane` 在共享网络上的 alias，容器内端口 `8443` |
| 区域数据面 DNS | `region-data.internal` | 区域 `gateway` 在共享网络上的 alias，容器内端口 `8443` |
| 中心门户 DNS | `tcgp.internal` | 中心 `gateway` alias；宿主机用 `curl --resolve` 访问 |
| 宿主机中心端口 | `80`、`443`、内部 mTLS `127.0.0.1:18444→8443` | 宿主机 `8443` 被占用时使用 `18444`；容器间仍用 `8443` |
| 宿主机区域端口 | `127.0.0.1:19443→8443`、Syslog TLS `127.0.0.1:16514→6514` | 单机模拟时避开中心 `443`；真实区域主机使用生产端口 |
| PostgreSQL | 中心 `127.0.0.1:15432`、区域 `127.0.0.1:25432` | 独立库、独立账号、`sslmode=require`，各自 TLS 证书 |
| Kafka | `127.0.0.1:19093→9093`，内部 DNS `kafka-center.internal:9093` | `INTERNAL:SASL_SSL` + `SCRAM-SHA-256`；`CONTROLLER:PLAINTEXT` 9094 仅集群内 |
| 规则目录 | `TCGP_RULES_DIR` 挂载 `/etc/tcgp/rules` | 需包含规则 JSON；本地 Vault 自签 CA 可随目录挂载 |

> 本地端口与共享网络是模拟手段；生产 D 拆分中中心内部 mTLS 固定暴露 `INTERNAL_MTLS_BIND:INTERNAL_MTLS_PORT`（默认/推荐 `8443`），区域 HTTPS 与 Syslog TLS 使用真实主机端口与 DNS，不得使用本文的临时 override 或临时端口替代生产配置。

## 5. 前置条件

1. 宿主机具备 Docker Engine、Docker Compose v2、`openssl`、`keytool`、`curl`、`jq`（可选）与可用本地镜像仓库 `127.0.0.1:5000`（本手册示例）。
2. 仓库工作区位于 `main` 或目标提交且已完成 `make verify-strict`（仅执行本地模拟时至少确认 `git status` clean 与当前 commit SHA）。
3. 如本地无外部 Vault/IdP，可使用既有本地模拟基础设施（如 `tcgp-vault`、`tcgp-test-idp`）；必须确认其接入新的模拟网络且别名可被两个 Compose 项目解析。
4. 注意本地镜像与生产交付差异：本地可先用缓存镜像启动中心与前端，但**区域数据面必须用当前 `main` 重新构建**，否则旧镜像不包含 Kafka TLS/SASL 客户端与内部 API Key 逻辑。
5. 准备独立临时目录（示例 `/tmp/tcgp-split-sim`），不要复用仓库内受版本控制目录存放秘密。

```bash
export REPO="/data/Codespace/TerminalComplianceGovernancePlatform"
export SIM="/tmp/tcgp-split-sim"
export NET="tcgp-split-sim"
export CENTER_PROJECT="tcgp-sim-center"
export REGION_PROJECT="tcgp-sim-region"
mkdir -p "$SIM"/{certs,center-secrets,region-secrets,rules,kafka/mounted,results}
chmod 700 "$SIM/center-secrets" "$SIM/region-secrets"
```

## 6. 操作步骤

### 6.1 清理旧本地 Docker Compose 环境

1. 先记录旧项目容器/卷/网络，再停止并删除旧项目资源（不要误删仍被其他共享服务占用的网络）：

```bash
docker ps -a --format '{{.Names}}\t{{.Status}}' | grep -E '^tcgp-prod' || true
docker volume ls --format '{{.Name}}' | grep -E '^tcgp-prod' || true
docker network ls --format '{{.Name}}' | grep -E '^tcgp-prod' || true
# 按旧项目实际 Compose 文件执行；示例为形态 D 单机项目
docker compose -p tcgp-prod -f "$REPO/deploy/compose/docker-compose.prod.yml" down -v --remove-orphans
```

2. 若提示 `Network tcgp-prod_tcgp Resource is still in use`，说明共享 Vault/IdP 等容器仍连接旧网络：
   - 先创建新网络并把共享服务接入新网络（保留别名）；
   - 再断开共享服务与旧网络的连接；
   - 最后删除旧网络。

```bash
docker network create --subnet 172.28.0.0/16 "$NET"
docker network connect --alias tcgp-vault "$NET" tcgp-vault 2>/dev/null || true
docker network connect --alias keycloak "$NET" tcgp-test-idp 2>/dev/null || true
docker network disconnect tcgp-prod_tcgp tcgp-vault 2>/dev/null || true
docker network disconnect tcgp-prod_tcgp tcgp-test-idp 2>/dev/null || true
docker network rm tcgp-prod_tcgp 2>/dev/null || true
```

3. 复核清理结果：`tcgp-prod` 无容器、卷、网络残留；共享服务在新网络中可解析。

```bash
docker ps -a --format '{{.Names}}' | grep -E '^tcgp-prod' || echo 'no tcgp-prod containers'
docker volume ls --format '{{.Name}}' | grep -E '^tcgp-prod' || echo 'no tcgp-prod volumes'
docker network ls --format '{{.Name}}' | grep -E '^tcgp-prod' || echo 'no tcgp-prod networks'
```

### 6.2 用当前 main 构建 data-plane 镜像

```bash
cd "$REPO/data-plane"
TAG="sim-main-$(git -C "$REPO" rev-parse --short HEAD)"
docker build -t "127.0.0.1:5000/tcgp/data-plane:${TAG}" .
docker push "127.0.0.1:5000/tcgp/data-plane:${TAG}"
docker image inspect "127.0.0.1:5000/tcgp/data-plane:${TAG}" \
  --format 'id={{.Id}} repoDigests={{json .RepoDigests}}'
```

要求：

- 构建必须使用当前 `main` 提交（记录 SHA 与镜像 digest）；**不得**用旧缓存镜像替代后仍声称验证 Kafka TLS/SASL。
- 本地渲染的 `region-render/compose.env` 中 `DATA_PLANE_IMAGE` 必须更新为本机新镜像（生产必须使用不可变 `@sha256:` digest，禁止 `latest`）。
- 如仅验证拓扑且未重构建中心镜像，只能验证网络/证书/中心旧镜像支持的接口，不能宣称当前代码全量通过。

### 6.3 生成本地 CA、证书与 Secret

生成四类独立信任域（应用入口、内部 mTLS、PostgreSQL、Kafka），不要把内部 mTLS CA 与应用 CA 混用：

| 信任域/文件 | 签发对象 | SAN/EKU 要求 |
|---|---|---|
| `app_ca.pem` | 中心/区域业务 TLS 与区域 Syslog TLS | 服务端证书 `serverAuth`；中心 SAN 含 `tcgp.internal,localhost,127.0.0.1`，区域 SAN 含 `region-data.internal,localhost,127.0.0.1` |
| `internal_mtls_ca.pem` | 中心内部 mTLS 服务端、区域数据面客户端 | 服务端证书 SAN 含 `control-plane-mtls.internal,control-plane,localhost,127.0.0.1`，EKU `serverAuth`；客户端证书 CN/SAN `region-data-plane`，EKU `clientAuth` |
| `pg_ca.pem` | 中心/区域 PostgreSQL 服务端 | SAN 分别为 `pg-center.internal`、`pg-region.internal` |
| `kafka_ca.pem` | Kafka broker 服务端 | SAN 含 `kafka-center.internal,localhost,127.0.0.1`，EKU `serverAuth` |

证书生成示例（按角色替换 `CN`/`SAN`/`EKU`，私钥与证书同目录并核对匹配）：

```bash
cd "$SIM/certs"
# 应用 CA（示例：中心证书；区域与 Syslog 证书同理）
openssl genrsa -out app_ca.key 2048
openssl req -x509 -new -nodes -key app_ca.key -sha256 -days 30 \
  -subj "/CN=tcgp-sim-app-ca" -out app_ca.pem \
  -addext "basicConstraints=critical,CA:TRUE" \
  -addext "keyUsage=critical,keyCertSign,cRLSign"

openssl genrsa -out center_tls.key 2048
openssl req -new -key center_tls.key -subj "/CN=tcgp.internal" -out center_tls.csr
cat > center_tls.ext <<'EXT'
basicConstraints=critical,CA:FALSE
keyUsage=critical,digitalSignature,keyEncipherment
extendedKeyUsage=critical,serverAuth
subjectAltName=DNS:tcgp.internal,DNS:localhost,IP:127.0.0.1
EXT
openssl x509 -req -in center_tls.csr -CA app_ca.pem -CAkey app_ca.key -CAcreateserial \
  -out "$SIM/center-secrets/tls_cert" -days 30 -sha256 -extfile center_tls.ext
cp center_tls.key "$SIM/center-secrets/tls_key"

# 内部 mTLS CA（示例：中心服务端证书与区域客户端证书）
openssl genrsa -out internal_ca.key 2048
openssl req -x509 -new -nodes -key internal_ca.key -sha256 -days 30 \
  -subj "/CN=tcgp-sim-internal-ca" -out internal_mtls_ca.pem \
  -addext "basicConstraints=critical,CA:TRUE" \
  -addext "keyUsage=critical,keyCertSign,cRLSign"
# 参考 §4 的 SAN/EKU 要求，用同一 gen_leaf 流程签发：
#   中心 internal_control_plane_cert/key（serverAuth，SAN 含 control-plane-mtls.internal）
#   区域 internal_data_plane_cert/key（clientAuth，CN/SAN region-data-plane）
# 并将 internal_mtls_ca 复制到中心/区域 secrets 目录
```

Secret 文件与约束（示例目录结构）：

```text
$SIM/center-secrets/
  db_app_password / db_migrate_password / postgres_admin_password   # 各 >=16 字节且互不相同
  oidc_client_secret / break_glass_credential                        # 按本地 IdP 配置
  tls_cert / tls_key
  internal_mtls_ca / internal_control_plane_cert / internal_control_plane_key
$SIM/region-secrets/
  db_app_password / db_migrate_password / postgres_admin_password
  tls_cert / tls_key / syslog_tls_cert / syslog_tls_key
  detection_identity_pepper                                          # >=32 字节随机值
  vault_token
  internal_mtls_ca / internal_data_plane_cert / internal_data_plane_key
  control_plane_api_key                                              # tcgp_ak_ 前缀；与中心库注册值一致
  kafka_tls_ca / kafka_sasl_password                                 # 与 Kafka broker 配置一致
```

```bash
# 示例：生成随机口令与机器身份 API Key（不打印值）
openssl rand -hex 24 > "$SIM/region-secrets/kafka_sasl_password"
printf 'tcgp_ak_%s' "$(openssl rand -base64 32 | tr '+/' '-_' | tr -d '=\n')" \
  > "$SIM/region-secrets/control_plane_api_key"
chmod 644 "$SIM/center-secrets/"* "$SIM/region-secrets/"*
# 目录保持 0700；容器挂载的 Secret 文件使用 0644 以适配非 root 容器（Runbook §4.1.3/§4.2.1）
chmod 600 "$SIM/certs/"*.key "$SIM/D-CENTER.env" "$SIM/D-REGION.env" 2>/dev/null || true
```

> 规则目录：把仓库/本地规则 JSON 复制到 `$SIM/rules`，并放入本地 Vault 自签 CA（如 `/etc/tcgp/rules/vault-ca.crt`）用于 `L3_VAULT_TLS_CA_FILE`；不要将任何私钥放入 `$SIM/rules`。

### 6.4 启动本地中间件（PostgreSQL TLS、Kafka SASL_SSL/SCRAM、Vault/IdP）

#### 6.4.1 PostgreSQL 16 TLS（中心/区域各一实例）

- 使用独立容器/卷，开启 `ssl=on`，挂载 `pg_ca.pem` 签发的 `server.crt/server.key`（容器内权限 `chown 70:70`、`chmod 600 server.key`），并把证书复制到 `$SIM/certs/pg-center/server.crt`、`$SIM/certs/pg-region/server.crt`。
- 容器需加入 `$NET`，设置别名 `pg-center.internal`、`pg-region.internal`；初始化 `tcgp_control`/`tcgp_data` 库及 `tcgp_migrate`/`tcgp_app` 角色。本地验证可用：

```bash
openssl s_client -starttls postgres -connect 127.0.0.1:15432 \
  -servername pg-center.internal -verify_hostname pg-center.internal \
  -CAfile "$SIM/certs/pg_ca.pem" </dev/null 2>&1 | grep 'Verify return code'
```

#### 6.4.2 Kafka 3.7 KRaft `SASL_SSL` + `SCRAM-SHA-256`

1. 使用独立 Kafka CA 生成 broker 证书（SAN 必须包含 `kafka-center.internal`），生成 PKCS12 keystore 与 truststore：

```bash
cd "$SIM/kafka"
STORE_PASS='<local-store-password>'   # 仅本地临时使用，不写入仓库/文档
openssl pkcs12 -export -in kafka-server.crt -inkey kafka-server.key \
  -certfile kafka_ca.pem -name kafka-server -out kafka-server.p12 \
  -passout "pass:${STORE_PASS}"
printf '%s' "$STORE_PASS" > keystore_credentials
printf '%s' "$STORE_PASS" > key_credentials
keytool -importcert -noprompt -alias kafka-ca -file kafka_ca.pem \
  -keystore kafka-truststore.p12 -storetype PKCS12 -storepass "$STORE_PASS"
cp kafka_ca.pem "$SIM/region-secrets/kafka_tls_ca"
```

2. 写入 `kafka/mounted/server.properties`（关键项）：

```properties
process.roles=broker,controller
node.id=1
controller.quorum.voters=1@kafka-center.internal:9094
listeners=INTERNAL://:9093,CONTROLLER://:9094
inter.broker.listener.name=INTERNAL
advertised.listeners=INTERNAL://kafka-center.internal:9093
controller.listener.names=CONTROLLER
listener.security.protocol.map=CONTROLLER:PLAINTEXT,INTERNAL:SASL_SSL
log.dirs=/var/lib/kafka/data
offsets.topic.replication.factor=1
transaction.state.log.replication.factor=1
transaction.state.log.min.isr=1
ssl.keystore.location=/etc/kafka/secrets/kafka-server.p12
ssl.keystore.password=<local-store-password>
ssl.key.password=<local-store-password>
ssl.keystore.type=PKCS12
ssl.truststore.location=/etc/kafka/secrets/kafka-truststore.p12
ssl.truststore.password=<local-store-password>
ssl.truststore.type=PKCS12
ssl.client.auth=none
sasl.enabled.mechanisms=SCRAM-SHA-256
sasl.mechanism.inter.broker.protocol=SCRAM-SHA-256
listener.name.internal.sasl.enabled.mechanisms=SCRAM-SHA-256
listener.name.internal.scram-sha-256.sasl.jaas.config=org.apache.kafka.common.security.scram.ScramLoginModule required username="tcgp-data-plane" password="<kafka-sasl-password>";
```

3. 生成 broker 使用的 JAAS 文件（与 `server.properties` 中凭据一致，不打印口令）：

```bash
SASL_PW=$(tr -d '\r\n' < "$SIM/region-secrets/kafka_sasl_password")
cat > "$SIM/kafka/kafka_server_jaas.conf" <<EOF
KafkaServer {
  org.apache.kafka.common.security.scram.ScramLoginModule required
  username="tcgp-data-plane"
  password="${SASL_PW}";
};
EOF
chmod 644 "$SIM/kafka/kafka_server_jaas.conf"
```

4. 预格式化卷并写入 SCRAM 凭据（密码来自 `$SIM/region-secrets/kafka_sasl_password`），再启动 broker：

```bash
CID=$(docker run --rm --entrypoint bash apache/kafka:3.7.0 -lc \
  '/opt/kafka/bin/kafka-storage.sh random-uuid')
SASL_PW=$(tr -d '\r\n' < "$SIM/region-secrets/kafka_sasl_password")
docker volume rm tcgp-sim-kafka-data 2>/dev/null || true
docker volume create tcgp-sim-kafka-data >/dev/null
docker run --rm -v tcgp-sim-kafka-data:/var/lib/kafka/data \
  -v "$SIM/kafka:/etc/kafka/secrets:ro" -v "$SIM/kafka/mounted:/mnt/shared/config:ro" \
  --entrypoint bash apache/kafka:3.7.0 -lc \
  "/opt/kafka/bin/kafka-storage.sh format -t ${CID} -c /mnt/shared/config/server.properties \
   --add-scram 'SCRAM-SHA-256=[name=tcgp-data-plane,password=${SASL_PW}]'"
docker run -d --name tcgp-sim-kafka --network "$NET" --network-alias kafka-center.internal \
  -p 127.0.0.1:19093:9093 \
  -e KAFKA_OPTS="-Djava.security.auth.login.config=/etc/kafka/secrets/kafka_server_jaas.conf" \
  -v tcgp-sim-kafka-data:/var/lib/kafka/data \
  -v "$SIM/kafka:/etc/kafka/secrets:ro" -v "$SIM/kafka/mounted:/mnt/shared/config:ro" \
  --entrypoint bash apache/kafka:3.7.0 -lc \
  'exec /opt/kafka/bin/kafka-server-start.sh /mnt/shared/config/server.properties'
```

要求与注意：

- `CLUSTER_ID` 必须使用 `kafka-storage.sh random-uuid` 生成的合法 base64 UUID；不要手工拼写固定字符串。
- 预格式化卷并 `--add-scram` 后，使用 `kafka-server-start.sh` 直接启动以避开镜像包装脚本的重复 `cluster.id` 校验；若使用镜像默认入口，需保证包装脚本不再触发格式化校验。
- 启动日志应出现 `Kafka Server started` 与 `Awaiting socket connections on 0.0.0.0:9093`；broker 只允许 9093 `SASL_SSL`，不得同时保留明文 9093 监听。
- 本地 `KAFKA_OPTS` 指向 `kafka_server_jaas.conf`（含 `ScramLoginModule`）；生产 Secret 与 CA 通过 `kafka_tls_ca`/`kafka_sasl_password` 注入，不进入仓库。

#### 6.4.3 Vault/IdP 与本地网络

- 如复用本地 `tcgp-vault`、`tcgp-test-idp`：按 §6.1 接入 `$NET`，确认 DNS 别名 `tcgp-vault`、`keycloak` 解析正常。
- 本地 Vault 为自签证书时，区域 `data-plane` 需设置 `L3_VAULT_TLS_CA_FILE=/etc/tcgp/rules/vault-ca.crt`（该 CA 随规则目录挂载到 `/etc/tcgp/rules`）；否则启动时会报 `x509: certificate signed by unknown authority` 并退出。

### 6.5 渲染 D 形态 center/region Compose 与本地模拟 override

1. 基于示例 profile 生成本地无密钥 profile（复制后按 §4 端口/DNS/路径改写，权限 `0600`），再使用受控部署脚本渲染：

```bash
cd "$REPO"
cp deploy/profiles/D-CENTER.env.example "$SIM/D-CENTER.env"
cp deploy/profiles/D-REGION.env.example "$SIM/D-REGION.env"
chmod 600 "$SIM/D-CENTER.env" "$SIM/D-REGION.env"
# 编辑 profile 后执行 configure（将渲染产物落到本地模拟目录）
bash scripts/release/tcgp-deploy.sh --topology D --role center \
  --profile "$SIM/D-CENTER.env" --render-dir "$SIM/center-render" \
  --report-dir "$SIM/center-report" --stage configure
bash scripts/release/tcgp-deploy.sh --topology D --role region \
  --profile "$SIM/D-REGION.env" --render-dir "$SIM/region-render" \
  --report-dir "$SIM/region-report" --stage configure
```

2. 静态校验（使用环境变量指定角色、Compose 文件与渲染出的 `compose.env`）：

```bash
COMPOSE_ROLE=center \
COMPOSE_FILE="$REPO/deploy/compose/docker-compose.prod-center.yml" \
COMPOSE_ENV_FILE="$SIM/center-render/compose.env" \
bash scripts/release/validate-compose-prod.sh
COMPOSE_ROLE=region \
COMPOSE_FILE="$REPO/deploy/compose/docker-compose.prod-region.yml" \
COMPOSE_ENV_FILE="$SIM/region-render/compose.env" \
bash scripts/release/validate-compose-prod.sh
```

> 门禁差异：`validate-compose-prod.sh` 要求所有 `image:` 使用不可变 `@sha256:` digest，生产/受控环境必须全部 pin digest 并通过；本地模拟若为省事使用本地缓存 tag（如 `127.0.0.1:5000/tcgp/...:tag`），该脚本会在镜像 digest 项报 `FAIL`，这是预期门禁差异，**不得据此声称生产静态校验通过**。如需本地也全绿，请将每个镜像通过 `docker image inspect --format '{{index .RepoDigests 0}}'` 获取的 `@sha256:` digest 写回 `compose.env` 后复跑。

3. profile 关键项（详见 `deploy/compose/prod/*.env.example` 与 Runbook §4.3.2/§4.3.3）：

| 平面 | 关键项示例 |
|---|---|
| 中心 | `TCGP_SECRETS_DIR`、`TCGP_DOMAIN=tcgp.internal`、`DATA_PLANE_URL=https://region-data.internal:8443`、`CENTER_ALLOWED_REGION_CIDR=172.28.0.0/16`、`CONTROL_PLANE_DB_URL`/`CONTROL_PLANE_FLYWAY_URL` 指向 `pg-center.internal` 且 `sslmode=require`、`INTERNAL_MTLS_BIND=127.0.0.1`、`INTERNAL_MTLS_PORT=18444`、`HTTPS_PORT=443`、`HTTP_PORT=80` |
| 区域 | `TCGP_SECRETS_DIR`、`TCGP_RULES_DIR`、`REGION_DATA_HOST=region-data.internal`、`INTERNAL_CONTROL_PLANE_URL=https://control-plane-mtls.internal:8443`、`REGION_POSTGRES_DSN`/`REGION_FLYWAY_URL` 指向 `pg-region.internal` 且 `sslmode=require`、`KAFKA_BROKERS=kafka-center.internal:9093`、`KAFKA_SECURITY_PROTOCOL=SASL_SSL`、`KAFKA_SASL_MECHANISM=SCRAM-SHA-256`、`KAFKA_SASL_USERNAME=tcgp-data-plane`、`KAFKA_TLS_CA_FILE=/run/secrets/kafka_tls_ca`、`KAFKA_SASL_PASSWORD_FILE=/run/secrets/kafka_sasl_password`、`SYSLOG_TLS_BIND=127.0.0.1`、`SYSLOG_TLS_PORT=16514`、`HTTPS_PORT=19443` |
| 区域 data-plane 额外项 | `L3_VAULT_ADDR=https://tcgp-vault:8200`、`L3_KMS_PROVIDER=vault`、`L3_KMS_KEY_ID`/`L3_HMAC_TENANT_KEY_ID`、`AUTONOMY_CONTROL_PLANE_URL`/`AUDIT_ARCHIVE_CONTROL_PLANE_URL`/`RULE_SYNC_CONTROL_PLANE_URL`/`EMERGENCY_STOP_CONTROL_PLANE_URL` 均指向内部 mTLS 8443、`CONTROL_PLANE_TLS_CA_FILE=/run/secrets/internal_mtls_ca`、客户端证书/私钥与 `CONTROL_PLANE_API_KEY_FILE=/run/secrets/control_plane_api_key`、`L3_VAULT_TLS_CA_FILE=/etc/tcgp/rules/vault-ca.crt`（本地自签 Vault 时） |

4. 本地模拟 override（**仅本地测试**）需完成：

- 两个项目的服务接入外部网络 `tcgp-split-sim`；
- 中心 `control-plane` 增加 `control-plane-mtls.internal` 别名；中心 `gateway` 增加 `tcgp.internal` 别名并挂载 `app_ca.pem` 用于校验；
- 区域 `gateway` 增加 `region-data.internal` 别名，并额外挂载 `internal_mtls_ca`、`internal_data_plane_cert`、`internal_data_plane_key`（仅用于从网关容器执行 mTLS 验证；生产网关不需要区域客户端私钥，禁止照搬）；
- 区域 `data-plane`/`gateway` 按 Compose 原生 Secrets 挂载 `/run/secrets/*`；`center` 和 `region` 均挂载 `app_ca.pem` 只读用于本地 curl/openssl 验证；
- 本地 `region-render/compose.env` 中 `DATA_PLANE_IMAGE` 使用 §6.2 新构建镜像；`compose.env` 权限 `0600`。

### 6.6 部署中心栈并注册匹配的 `control_plane_api_key`

1. 启动中心迁移与服务，等待健康：

```bash
cd "$REPO"
CENTER=(docker compose --env-file "$SIM/center-render/compose.env" \
  -f deploy/compose/docker-compose.prod-center.yml \
  -f "$SIM/center.override.yml" -p "$CENTER_PROJECT")
"${CENTER[@]}" run --rm migrate-control
"${CENTER[@]}" up -d --wait control-plane frontend gateway
docker ps -a --filter "name=${CENTER_PROJECT}" --format '{{.Names}}\t{{.Status}}\t{{.Ports}}'
```

预期：`migrate-control` 退出码 0、27 个控制面迁移成功；`control-plane`、`frontend`、`gateway` 均 `healthy`；中心门户 `https://tcgp.internal/api/v1/health` 返回 `UP`。

2. 在中心库注册与 `$SIM/region-secrets/control_plane_api_key` 匹配的机器身份：

- **生产/受控环境**：通过控制面 `POST /api/v1/auth/api-keys`（管理员 OIDC 会话）签发，绑定具体租户、区域与最小角色 scope，明文仅写入区域 Secret；本文的直接 SQL 仅限本地模拟，禁止在生产使用。
- **本地模拟（直接 SQL）**：使用明文密钥的 SHA-256 十六进制哈希与前 16 位前缀插入 `api_key`；`roles` 当前内置角色矩阵下 `AUDIT_ARCHIVE` 仅 `ADMIN` 具备，本地模拟使用 `ADMIN` 以覆盖审计锚定上报，生产应按实际接口评估最小权限并缩短有效期。

```bash
RAW=$(tr -d '\r\n' < "$SIM/region-secrets/control_plane_api_key")
PREFIX=$(printf '%s' "$RAW" | cut -c1-16)
HASH=$(printf '%s' "$RAW" | sha256sum | awk '{print $1}')
ID=$(python3 -c 'import uuid; print(uuid.uuid4())')
TENANT='11111111-1111-4111-8111-111111111111'
REGION='22222222-2222-4222-8222-222222222222'
docker exec -i tcgp-sim-pg-center psql -U postgres -d tcgp_control -v ON_ERROR_STOP=1 <<SQL
INSERT INTO api_key (api_key_id, tenant_id, region_id, name, key_prefix, key_hash, roles,
  expires_at, revoked_at, revoked_by, revoke_reason, rotated_from, created_by, created_at, last_used_at)
VALUES ('${ID}', '${TENANT}', '${REGION}', 'region-data-plane-sim', '${PREFIX}', '${HASH}', 'ADMIN',
  now() + interval '180 days', NULL, NULL, NULL, NULL, 'local-sim', now(), NULL)
ON CONFLICT (key_hash) DO UPDATE SET
  tenant_id = EXCLUDED.tenant_id, region_id = EXCLUDED.region_id, name = EXCLUDED.name,
  key_prefix = EXCLUDED.key_prefix, roles = EXCLUDED.roles, expires_at = EXCLUDED.expires_at,
  revoked_at = NULL, revoked_by = NULL, revoke_reason = NULL;
SQL
# 只打印脱敏字段，禁止输出完整 key/明文
docker exec tcgp-sim-pg-center psql -U postgres -d tcgp_control -c \
  "SELECT api_key_id, name, key_prefix, left(key_hash,12)||'...' AS hash_prefix, roles, expires_at > now() AS active, revoked_at IS NULL AS not_revoked FROM api_key;"
```

### 6.7 部署区域栈并确认内部业务链路

1. 运行区域迁移并启动 `data-plane` 与 `gateway`：

```bash
cd "$REPO"
REGION=(docker compose --env-file "$SIM/region-render/compose.env" \
  -f deploy/compose/docker-compose.prod-region.yml \
  -f "$SIM/region.override.yml" -p "$REGION_PROJECT")
"${REGION[@]}" run --rm migrate-region
"${REGION[@]}" up -d --force-recreate --wait data-plane gateway
docker ps -a --filter "name=${REGION_PROJECT}" --format '{{.Names}}\t{{.Status}}\t{{.Ports}}'
```

预期：`migrate-region` 退出码 0、38 个区域迁移成功；`gateway` `healthy`；`data-plane` 保持运行。

2. 检查关键日志（应无 401/错误，且出现内部业务成功）：

```bash
docker logs "${REGION_PROJECT}-data-plane-1" 2>&1 | \
  grep -E 'data-plane listening|autonomy reconcile|audit archive run|audit archive error|failed'
```

预期：

- `data-plane listening on :8081 region=...`
- `autonomy reconcile state=ONLINE ... failures=0`
- `audit archive run archived=0 anchored=true pending=0 dropped=0`
- 无 `audit archive error: ... HTTP 401`、无 Kafka 认证/连接错误。

## 7. 验证步骤

### 7.1 跨平面可达性与 mTLS 正/反例

```bash
# 1) 中心→区域：在中心网关容器内访问区域 HTTPS 8443
docker exec "${CENTER_PROJECT}-gateway-1" sh -c \
  'curl --cacert /tmp/app_ca.pem -sS -w "\nhttp=%{http_code} ssl_verify=%{ssl_verify_result}\n" https://region-data.internal:8443/api/v1/health'

# 2) 中心控制面容器直接访问区域（验证信任库与 DNS）
docker exec "${CENTER_PROJECT}-control-plane-1" bash -lc \
  "printf 'GET /api/v1/health HTTP/1.1\r\nHost: region-data.internal\r\nConnection: close\r\n\r\n' | \
   /usr/bin/openssl s_client -connect region-data.internal:8443 \
   -servername region-data.internal -verify_hostname region-data.internal \
   -CAfile /tmp/app_ca.pem -quiet"

# 3) 区域→中心内部 mTLS（携带客户端证书）
docker exec "${REGION_PROJECT}-gateway-1" sh -c \
  'curl --cacert /tmp/mtls/internal_mtls_ca \
    --cert /tmp/mtls/internal_data_plane_cert \
    --key /tmp/mtls/internal_data_plane_key \
    -sS -w "\nhttp=%{http_code} ssl_verify=%{ssl_verify_result}\n" \
    https://control-plane-mtls.internal:8443/api/v1/health'

# 4) 反例：不携带客户端证书应被拒绝（TLS alert certificate required / curl rc=56）
docker exec "${REGION_PROJECT}-gateway-1" sh -c \
  'curl --cacert /tmp/mtls/internal_mtls_ca -sS -o /dev/null \
    -w "http=%{http_code}\n" https://control-plane-mtls.internal:8443/api/v1/health'

# 5) 宿主机（使用 --resolve 模拟 DNS）
curl -sS --resolve tcgp.internal:443:127.0.0.1 \
  --cacert "$SIM/certs/app_ca.pem" https://tcgp.internal/api/v1/health
curl -sS --resolve region-data.internal:19443:127.0.0.1 \
  --cacert "$SIM/certs/app_ca.pem" https://region-data.internal:19443/api/v1/health
curl -sS --resolve control-plane-mtls.internal:18444:127.0.0.1 \
  --cacert "$SIM/certs/internal_mtls_ca.pem" \
  --cert "$SIM/region-secrets/internal_data_plane_cert" \
  --key "$SIM/region-secrets/internal_data_plane_key" \
  https://control-plane-mtls.internal:18444/api/v1/health
```

通过标准：

| 检查 | 通过标准 |
|---|---|
| 中心→区域 | `http=200 ssl_verify=0`，body 含 `"service":"data-plane"`、`"status":"UP"` |
| 区域→中心 mTLS（带客户端证书） | `http=200 ssl_verify=0`，body 含 `"service":"control-plane"` |
| 区域→中心 mTLS（无客户端证书） | curl 非 0（TLS 1.3 为 `alert certificate required`），`http=000` |
| 宿主机三入口 | 中心 443、区域 19443、中心内部 mTLS 18444 均 HTTP 200 |

### 7.2 证书链、SAN/EKU、私钥匹配与数据库/Syslog TLS

```bash
# 链校验（正例与跨 CA 反例）
openssl verify -CAfile "$SIM/certs/app_ca.pem" "$SIM/center-secrets/tls_cert"
openssl verify -CAfile "$SIM/certs/app_ca.pem" "$SIM/region-secrets/tls_cert"
openssl verify -CAfile "$SIM/certs/app_ca.pem" "$SIM/region-secrets/syslog_tls_cert"
openssl verify -CAfile "$SIM/certs/internal_mtls_ca.pem" "$SIM/center-secrets/internal_control_plane_cert"
openssl verify -CAfile "$SIM/certs/internal_mtls_ca.pem" "$SIM/region-secrets/internal_data_plane_cert"

# SAN/EKU/有效期检查
openssl x509 -in "$SIM/center-secrets/tls_cert" -noout -subject -issuer -dates \
  -ext subjectAltName -ext extendedKeyUsage
openssl x509 -in "$SIM/region-secrets/internal_data_plane_cert" -noout \
  -subject -issuer -ext subjectAltName -ext extendedKeyUsage

# 主机名与握手校验（含 PostgreSQL starttls 与 Syslog TLS）
openssl s_client -connect 127.0.0.1:443 -servername tcgp.internal \
  -verify_hostname tcgp.internal -CAfile "$SIM/certs/app_ca.pem" </dev/null 2>&1 | grep 'Verify return code'
openssl s_client -connect 127.0.0.1:19443 -servername region-data.internal \
  -verify_hostname region-data.internal -CAfile "$SIM/certs/app_ca.pem" </dev/null 2>&1 | grep 'Verify return code'
openssl s_client -connect 127.0.0.1:16514 -servername region-data.internal \
  -verify_hostname region-data.internal -CAfile "$SIM/certs/app_ca.pem" </dev/null 2>&1 | grep 'Verify return code'
openssl s_client -starttls postgres -connect 127.0.0.1:15432 \
  -servername pg-center.internal -verify_hostname pg-center.internal \
  -CAfile "$SIM/certs/pg_ca.pem" </dev/null 2>&1 | grep 'Verify return code'
openssl s_client -starttls postgres -connect 127.0.0.1:25432 \
  -servername pg-region.internal -verify_hostname pg-region.internal \
  -CAfile "$SIM/certs/pg_ca.pem" </dev/null 2>&1 | grep 'Verify return code'

# 私钥匹配（证书公钥哈希 == 私钥公钥哈希）
pub_cert() { openssl x509 -in "$1" -pubkey -noout | openssl pkey -pubin -outform DER | sha256sum | awk '{print $1}'; }
pub_key()  { openssl pkey -in "$1" -pubout -outform DER | sha256sum | awk '{print $1}'; }
[ "$(pub_cert "$SIM/center-secrets/tls_cert")" = "$(pub_key "$SIM/center-secrets/tls_key")" ] && echo 'center tls key match'
```

通过标准：

- 全部证书链校验 `OK`；跨 CA 校验必须失败（内部证书不被业务 CA 信任，业务证书不被内部 CA 信任）。
- 业务证书 EKU 为 `TLS Web Server Authentication`；内部 mTLS 服务端为 `serverAuth`、区域客户端为 `clientAuth`。
- 所有 `openssl s_client -verify_hostname` 输出 `Verify return code: 0 (ok)`；错误主机名返回 `hostname mismatch`。
- 证书 SAN 包含实际使用的 DNS 名称；PostgreSQL/Syslog TLS 均通过。

### 7.3 Kafka `SASL_SSL` + `SCRAM-SHA-256` 真实握手与数据面消息链路

1. 制作客户端配置 `kafka/client.properties`（内容与 `$SIM/region-secrets` 一致，不提交仓库）：

```properties
security.protocol=SASL_SSL
sasl.mechanism=SCRAM-SHA-256
sasl.jaas.config=org.apache.kafka.common.security.scram.ScramLoginModule required username="tcgp-data-plane" password="<kafka-sasl-password>";
ssl.truststore.location=/etc/kafka/secrets/kafka-truststore.p12
ssl.truststore.password=<local-store-password>
ssl.truststore.type=PKCS12
ssl.endpoint.identification.algorithm=HTTPS
```

```bash
# 反例客户端配置（仅本地验证使用）
cp "$SIM/kafka/client.properties" "$SIM/kafka/client-wrong.properties"
sed -i 's/password="[^"]*"/password="wrong-password-0000"/' "$SIM/kafka/client-wrong.properties"
printf 'security.protocol=PLAINTEXT\n' > "$SIM/kafka/client-plaintext.properties"
```

2. 验证 broker TLS 与 SASL 认证正/反例：

```bash
# TLS 证书与主机名
openssl s_client -connect 127.0.0.1:19093 -servername kafka-center.internal \
  -verify_hostname kafka-center.internal -CAfile "$SIM/kafka/kafka_ca.pem" </dev/null 2>&1 | \
  grep 'Verify return code'

# SASL_SSL + SCRAM-SHA-256 正例（输出 broker API versions）
docker run --rm --network "$NET" -v "$SIM/kafka:/etc/kafka/secrets:ro" \
  --entrypoint bash apache/kafka:3.7.0 -lc \
  '/opt/kafka/bin/kafka-broker-api-versions.sh --bootstrap-server kafka-center.internal:9093 \
   --command-config /etc/kafka/secrets/client.properties | head -5'

# 错误密码反例：应出现 SaslAuthenticationException（认证失败）
docker run --rm --network "$NET" -v "$SIM/kafka:/etc/kafka/secrets:ro" \
  --entrypoint bash apache/kafka:3.7.0 -lc \
  'timeout 12 /opt/kafka/bin/kafka-broker-api-versions.sh \
   --bootstrap-server kafka-center.internal:9093 \
   --command-config /etc/kafka/secrets/client-wrong.properties 2>&1 | tail -3'

# PLAINTEXT 客户端反例：应连接失败（broker 仅监听 SASL_SSL）
docker run --rm --network "$NET" -v "$SIM/kafka:/etc/kafka/secrets:ro" \
  --entrypoint bash apache/kafka:3.7.0 -lc \
  'timeout 12 /opt/kafka/bin/kafka-broker-api-versions.sh \
   --bootstrap-server kafka-center.internal:9093 \
   --command-config /etc/kafka/secrets/client-plaintext.properties 2>&1 | tail -3'
```

3. 验证数据面真正通过 `SASL_SSL`/`SCRAM-SHA-256` 生产并消费消息：

```bash
# 创建 topic（使用 SASL_SSL 客户端配置）
docker exec tcgp-sim-kafka bash -lc \
  '/opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka-center.internal:9093 \
   --command-config /etc/kafka/secrets/client.properties \
   --create --if-not-exists --topic detected.results --partitions 1 --replication-factor 1'

# 启动带 SASL_SSL 配置的消费端（后台容器）
docker rm -f tcgp-sim-kafka-consumer 2>/dev/null || true
docker run -d --name tcgp-sim-kafka-consumer --network "$NET" \
  -v "$SIM/kafka:/etc/kafka/secrets:ro" --entrypoint bash apache/kafka:3.7.0 -lc \
  '/opt/kafka/bin/kafka-console-consumer.sh --bootstrap-server kafka-center.internal:9093 \
   --consumer.config /etc/kafka/secrets/client.properties \
   --topic detected.results --from-beginning --group sim-verifier --timeout-ms 60000 --max-messages 10'

# 通过区域 Syslog TLS（本地映射 16514→6514）发送 6 条 RFC5424 事件，触发检测结果与 Outbox
python3 - <<'PY'
import socket, ssl, time
from datetime import datetime, timezone, timedelta
ctx = ssl.create_default_context(cafile="/tmp/tcgp-split-sim/certs/app_ca.pem")
now = datetime.now(timezone.utc)
msgs = []
for i in range(6):
    ts = (now + timedelta(milliseconds=i)).strftime('%Y-%m-%dT%H:%M:%S.%fZ')
    msgs.append(f'<34>1 {ts} host-001 tcgp-agent - - [meta@32473 '
                f'event_id="evt-split-{i:03d}" event.type="auth.failure" '
                f'device.group="office" mac="00:00:5e:00:53:01" ip="192.0.2.8" '
                f'device.hostname="host-001"] login failure {i}\n')
with socket.create_connection(("127.0.0.1", 16514), timeout=5) as raw:
    with ctx.wrap_socket(raw, server_hostname="region-data.internal") as s:
        s.sendall("".join(msgs).encode())
        time.sleep(0.5)
print("sent", len(msgs))
PY
```

4. 采集验证结果：

```bash
curl -sS --resolve region-data.internal:19443:127.0.0.1 \
  --cacert "$SIM/certs/app_ca.pem" \
  https://region-data.internal:19443/api/v1/ingest/stats | jq .
curl -sS --resolve region-data.internal:19443:127.0.0.1 \
  --cacert "$SIM/certs/app_ca.pem" \
  https://region-data.internal:19443/api/v1/detection/stats | jq .
docker exec tcgp-sim-pg-region psql -U postgres -d tcgp_data -c \
  "SELECT count(*) AS outbox_total, count(published_at) AS outbox_published, count(*) FILTER (WHERE last_error IS NOT NULL) AS outbox_errors FROM outbox;"
docker exec tcgp-sim-pg-region psql -U postgres -d tcgp_data -c \
  "SELECT rule_id, verdict, count(*) FROM compliance_result GROUP BY rule_id, verdict ORDER BY rule_id, verdict;"
docker logs tcgp-sim-kafka-consumer 2>&1 | tail -20
```

通过标准：

| 检查 | 通过标准 |
|---|---|
| broker TLS | `Verify return code: 0 (ok)`，证书 SAN 含 `kafka-center.internal` |
| SASL/SCRAM 正例 | `kafka-broker-api-versions.sh` 返回 broker API versions，退出码 0 |
| 错误密码/明文反例 | 错误密码出现 `SaslAuthenticationException`；明文客户端无法完成连接 |
| 数据面消息链路 | `/api/v1/ingest/stats` 的 `received=6, emitted=6, dead_lettered=0`；`/api/v1/detection/stats` 的 `outbox_published > 0` 且 `outbox_failed=0`；区域库 `outbox_total = outbox_published`、`outbox_errors=0`；消费端输出含 `tcgp.compliance.result.v1`；`R-BRUTE-001` 出现 `FAIL` 结果 |
| broker 日志 | 新 data-plane 启动后不再出现 `SSL handshake failed`/`Failed authentication` 循环（旧镜像曾以明文访问 9093 触发该日志，属镜像版本不符） |

### 7.4 区域→中心内部业务链路验证

除依赖数据面日志外，还直接从区域侧容器携带 mTLS 客户端证书与 `X-Api-Key` 调用内部只读接口：

```bash
docker run --rm --user 0:0 --network "$NET" \
  -v "$SIM/region-secrets:/run/secrets:ro" \
  --entrypoint sh nginxinc/nginx-unprivileged:1.27-alpine -c '
    KEY=$(tr -d "\r\n" < /run/secrets/control_plane_api_key)
    curl --cacert /run/secrets/internal_mtls_ca \
      --cert /run/secrets/internal_data_plane_cert \
      --key /run/secrets/internal_data_plane_key \
      -sS -w "\nhttp=%{http_code} ssl_verify=%{ssl_verify_result}\n" \
      -H "X-Api-Key: ${KEY}" \
      -H "X-Tenant-Id: 11111111-1111-4111-8111-111111111111" \
      -H "X-Region-Id: 22222222-2222-4222-8222-222222222222" \
      "https://control-plane-mtls.internal:8443/api/v1/rules:desired-state"
  '
```

通过标准与证据：

```bash
# 1) 内部只读接口返回 200，body 含租户/区域及 releases/policies/configs
# 2) 去掉 X-Api-Key 后返回 401（认证失败）
# 3) 中心库 API Key 已被业务调用更新 last_used_at
docker exec tcgp-sim-pg-center psql -U postgres -d tcgp_control -c \
  "SELECT name, key_prefix, roles, last_used_at IS NOT NULL AS used, last_used_at, expires_at > now() AS active, revoked_at IS NULL AS not_revoked FROM api_key;"

# 4) 数据面日志出现自治在线与审计锚定成功
docker logs "${REGION_PROJECT}-data-plane-1" 2>&1 | \
  grep -E 'autonomy reconcile state=|audit archive run|audit archive error'
```

通过标准：内部接口 `http=200 ssl_verify=0`；`api_key.last_used_at` 非空、未吊销、未过期；`autonomy reconcile state=ONLINE ... failures=0`；`audit archive run ... anchored=true pending=0`；无 `HTTP 401` 错误。

## 8. 故障排查

| 现象 | 根因 | 处置 |
|---|---|---|
| `Network tcgp-prod_tcgp Resource is still in use` | 共享 Vault/IdP 仍连接旧网络 | 先接入新网络并保留 alias，再从旧网络断开，最后删除旧网络 |
| 区域 `data-plane` 重启，日志 `x509: certificate signed by unknown authority`（Vault） | 本地 Vault 自签 CA 未被信任 | 确认规则目录含 `vault-ca.crt`，在 `data-plane.env` 设置 `L3_VAULT_TLS_CA_FILE=/etc/tcgp/rules/vault-ca.crt` |
| 区域日志 `HTTP 401 API Key 无效`，自治 `OFFLINE` | 区域 `control_plane_api_key` 未在中心库注册，或租户/区域/角色/有效期不匹配 | 用明文密钥 SHA-256 哈希与前 16 位前缀核对 `api_key`；生产通过 `/api/v1/auth/api-keys` 签发并保存完整明文到 Secret；重启 data-plane 或触发对账 |
| 区域→中心 mTLS 报 `alert certificate required` | 客户端未带证书、证书/私钥路径不对或证书 EKU 非 `clientAuth` | 检查数据面 Secret 挂载路径与文件权限；验证证书链和 EKU；确认 `INTERNAL_CONTROL_PLANE_URL` 为 8443 内部入口而非普通 Ingress |
| mTLS 连接失败/主机名不匹配 | 服务端证书 SAN 不含内部入口 DNS，或 CA 不匹配 | 为中心内部证书添加 `control-plane-mtls.internal` SAN；用 `openssl s_client -verify_hostname` 验证 |
| Kafka 日志 `Failed authentication ... SSL handshake failed` 循环，且来源是区域 data-plane | data-plane 仍是旧镜像（不理解 `KAFKA_SECURITY_PROTOCOL`）或 broker 改为 TLS 后未替换 | 用当前 `main` 重新构建 data-plane 镜像并更新 `compose.env`，强制 recreate；确认镜像 digest 为新建产物 |
| Kafka 日志 `Invalid cluster.id ... Expected Some(...), but read ...` | 手工 cluster ID 非法，或包装脚本重复校验预格式化卷 | 使用 `kafka-storage.sh random-uuid` 生成合法 ID；预格式化卷带 `--add-scram` 后用 `kafka-server-start.sh` 直接启动 |
| `SaslAuthenticationException` | SCRAM 密码与 `--add-scram` 写入的密码不一致、用户名不是 `tcgp-data-plane`，或 `sasl.mechanism` 不匹配 | 使用同一份 `kafka_sasl_password` 重新格式化或更新 SCRAM 凭据，核对 `client.properties` 用户名/机制 |
| 数据面发布 0 条/Outbox 不推进 | 未产生检测结果、规则目录缺失/时间窗口未达阈值、Kafka topic 未创建或认证失败 | 查看 `/api/v1/ingest/stats`、`/api/v1/detection/stats`、outbox 行 `last_error`、Kafka 日志；使用测试事件触发规则阈值 |
| 宿主机 8443 被占用 | 其他服务占用 8443 | 仅改变宿主机映射端口（如 18444）与 profile 的 `INTERNAL_MTLS_PORT`，容器内仍使用 8443，证书 SAN 无需改；生产使用独立主机/端口规划 |
| 临时容器读取 Secret `Permission denied` | secrets 目录 `0700`，非 root 临时容器无权限 | 使用 Compose Secret 挂载或为验证容器临时指定 `--user 0:0`；不要放宽生产目录权限 |
| 容器无法解析 `region-data.internal` 等别名 | 服务未接入共享网络或 alias 未生效 | `docker network inspect "$NET"` 检查两个项目服务与别名；检查容器内 DNS |

## 9. 安全边界、限制与清理

- **仅本地模拟**：共享 Docker 网络、宿主机替代端口、直接 SQL 注册 API Key、网关容器额外挂载区域客户端证书/私钥均为本地验证手段；生产必须使用真实跨节点 DNS/私网 LB/TLS 透传、受控 Secret、控制面 API 签发 API Key、固定 digest 与逐环境风险接受。
- **本次实测环境限制**：中心/前端可能使用缓存本地镜像；本地 Kafka 为单节点 KRaft、单副本、TLS/SASL 测试专用配置，不提供 HA/性能/容量结论；本地 IdP/Vault 为测试实例；不替代目标环境现场验收。
- **秘密清理**：操作结束后删除本地临时目录与测试卷，禁止把 `/tmp/tcgp-split-sim` 中任何文件复制进仓库或聊天记录；如需保存证据，只保存脱敏命令输出、报告与 digest。

```bash
# 停止并清理本地模拟 Compose 栈（按需保留/重新连接共享 Vault 与 IdP）
docker compose --env-file "$SIM/region-render/compose.env" \
  -f deploy/compose/docker-compose.prod-region.yml \
  -f "$SIM/region.override.yml" -p "$REGION_PROJECT" down -v --remove-orphans
docker compose --env-file "$SIM/center-render/compose.env" \
  -f deploy/compose/docker-compose.prod-center.yml \
  -f "$SIM/center.override.yml" -p "$CENTER_PROJECT" down -v --remove-orphans
# 清理模拟中间件与网络前，确认共享 Vault/IdP 已迁移到目标网络
docker rm -f tcgp-sim-kafka tcgp-sim-kafka-consumer tcgp-sim-pg-center tcgp-sim-pg-region 2>/dev/null || true
docker volume rm tcgp-sim-kafka-data tcgp-sim-pg-center-data tcgp-sim-pg-region-data 2>/dev/null || true
# 如保留共享 Vault/IdP，先接入其他网络/恢复原配置再删网络
docker network rm "$NET" 2>/dev/null || true
```

## 10. 检查清单

- [ ] 旧 `tcgp-prod` 容器、卷、网络已清理且无残留；共享 Vault/IdP 已接入新网络或有明确保留说明。
- [ ] `data-plane` 镜像由当前 `main` 构建并记录 commit SHA 与 digest；`compose.env` 已指向新镜像。
- [ ] 应用 CA、内部 mTLS CA、PG CA、Kafka CA 相互独立；业务/内部/PG/Kafka 证书 SAN、EKU、有效期正确且私钥匹配。
- [ ] 中心/区域 Secret 目录权限符合要求，`control_plane_api_key` 为 `tcgp_ak_` 前缀且与中心库注册值一致。
- [ ] PostgreSQL TLS 双实例启用，`sslmode=require`；Kafka 仅 9093 `SASL_SSL`，无明文监听。
- [ ] 中心迁移 27 个成功、区域迁移 38 个成功；中心/区域服务健康。
- [ ] 跨平面中心→区域 HTTPS 返回 200 且 `ssl_verify=0`；区域→中心内部 mTLS 带证书 200、无证书被拒绝。
- [ ] 证书链、SAN/EKU、私钥匹配、交叉 CA 反例、错误主机名反例、PG/Syslog TLS 校验全部通过。
- [ ] Kafka SASL_SSL/SCRAM 正例通过、错误密码与 PLAINTEXT 反例被拒绝。
- [ ] 区域 data-plane 产生的检测结果经 Outbox 发布到 Kafka，消费端收到 `tcgp.compliance.result.v1`，`outbox_failed=0`。
- [ ] 区域→中心内部只读接口携带 mTLS + `X-Api-Key` 返回 200，缺失 API Key 返回 401；`last_used_at` 更新；自治 `ONLINE failures=0`、审计锚定 `anchored=true pending=0`。
- [ ] 证据已脱敏保存；未提交任何 Secret/私钥/明文密钥。

## 11. 附录

### 11.1 本次实测记录（2026-12-31，本地模拟）

| 项 | 结果 |
|---|---|
| 仓库基线 | `main@b435035`（PR #426 已合并；本地模拟文件均在 `/tmp/tcgp-split-sim`，未提交仓库） |
| 镜像 | `data-plane` 由当前 `main` 构建并推送本地仓库，digest `sha256:c153a042d44fa7518730a0bbe5a45dbd320477cf074a804d7498ca8eda92630c`；中心/前端沿用本地缓存镜像（仅用于模拟拓扑） |
| 拆分部署 | 中心迁移 27 个成功、3 个服务健康；区域迁移 38 个成功、data-plane/gateway 健康 |
| 跨平面与证书 | 28 项检查全部 `PASS`（中心→区域 HTTPS、区域→中心 mTLS 正/反例、业务/内部证书链与 SAN/EKU/密钥匹配、PG TLS、Syslog TLS、Kafka 9093 TCP） |
| Kafka TLS/SASL | broker 使用独立 Kafka CA + PKCS12 + `SCRAM-SHA-256`；SASL_SSL 正例通过，错误密码 `SaslAuthenticationException`、PLAINTEXT 失败；数据面发送 6 条 Syslog TLS 事件后 `outbox_published=36/outbox_failed=0`，SASL_SSL 消费端收到 `tcgp.compliance.result.v1`，`R-BRUTE-001` 产生 1 条 `FAIL` |
| 内部业务链路 | 中心库注册 API Key 后 `api_key.last_used_at` 更新；内部 `/api/v1/rules:desired-state` 携带 mTLS + API Key 返回 `HTTP 200`（无 API Key 返回 `401`）；区域日志 `autonomy reconcile state=ONLINE ... failures=0`、`audit archive run ... anchored=true pending=0` |
| 专项复核 | Kafka SASL_SSL 与内部业务链路专项检查 21 项全部 `PASS`（数据面镜像/环境、Kafka TLS 主机名、SASL 正反例、消费端收到合规结果、Outbox 36/36 已发布、R-BRUTE-001 FAIL、API Key `last_used_at`、自治/审计锚定、内部 API 200/401） |
| 验收结论 | 本地模拟范围内 PASS；不代表目标环境多主机/HA/容量/企业 IdP/KMS 验收通过 |

### 11.2 常用变量速查

```bash
REPO=/data/Codespace/TerminalComplianceGovernancePlatform
SIM=/tmp/tcgp-split-sim
NET=tcgp-split-sim
TENANT=11111111-1111-4111-8111-111111111111
REGION=22222222-2222-4222-8222-222222222222
```

### 11.3 本次实测关键错误速记

- 旧 data-plane 镜像（`release-0.13.1`）会忽略 `KAFKA_SECURITY_PROTOCOL=SASL_SSL` 并以明文访问 9093，导致 Kafka 日志循环 `SSL handshake failed`；必须使用当前 `main` 构建镜像。
- 本地 Vault 自签证书需显式配置 `L3_VAULT_TLS_CA_FILE`，否则 data-plane 启动失败重试。
- Kafka 包装脚本对预格式化卷再次校验 `cluster.id` 时可能报“期望值与读取值看似相同”的错误；使用 `kafka-storage.sh random-uuid` 生成合法 ID，并用 `kafka-server-start.sh` 直接启动预格式化卷。
- 未注册 API Key 时 mTLS 已成功到达控制面，但业务接口返回 `401 API Key 无效`；注册时哈希必须对明文做 `strings.TrimSpace` 后 UTF-8 字节的 SHA-256，前缀为前 16 个字符。
