#!/usr/bin/env bash
# 验证检测结果已写区域库，并由 Outbox relay 实际投递到 Kafka。
set -euo pipefail

COMPOSE_FILE="${COMPOSE_FILE:-deploy/compose/docker-compose.dev.yml}"
COMPOSE_OVERRIDE="${COMPOSE_OVERRIDE:-}"
TENANT_ID="${DETECTION_TENANT_ID:-11111111-1111-4111-8111-111111111111}"
REGION_ID="${REGION_ID:-22222222-2222-4222-8222-222222222222}"
TOPIC="${DETECTION_OUTBOX_TOPIC:-detected.results}"
DELIVERY_ATTEMPTS="${DELIVERY_ATTEMPTS:-20}"

compose=(docker compose -f "${COMPOSE_FILE}")
if [[ -n "${COMPOSE_OVERRIDE}" ]]; then
  compose+=(-f "${COMPOSE_OVERRIDE}")
fi

if ! command -v docker >/dev/null 2>&1; then
  echo "FAIL docker 未安装，无法验证区域库与 Kafka 投递" >&2
  exit 1
fi

query() {
  "${compose[@]}" exec -T postgres psql -U tcgp -d tcgp -Atqc "$1"
}

for ((attempt = 0; attempt < DELIVERY_ATTEMPTS; attempt++)); do
  result_count="$(query "SELECT count(*) FROM compliance_result WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}';")"
  published_count="$(query "SELECT count(*) FROM outbox WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND published_at IS NOT NULL;")"
  unpublished_count="$(query "SELECT count(*) FROM outbox WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND published_at IS NULL;")"
  if (( result_count >= 3 && published_count >= 3 && unpublished_count == 0 )); then
    break
  fi
  sleep 1
done

if (( result_count < 3 || published_count < 3 || unpublished_count != 0 )); then
  echo "FAIL 持久化/Outbox 计数异常: results=${result_count} published=${published_count} unpublished=${unpublished_count}" >&2
  exit 1
fi

messages_file="$(mktemp)"
trap 'rm -f "${messages_file}"' EXIT
"${compose[@]}" exec -T kafka timeout 20 /opt/kafka/bin/kafka-console-consumer.sh \
  --bootstrap-server localhost:9092 --topic "${TOPIC}" --from-beginning \
  --max-messages 3 --timeout-ms 15000 >"${messages_file}"

python3 - "${messages_file}" <<'PY'
import json
import sys

path = sys.argv[1]
events = []
with open(path, encoding="utf-8") as handle:
    for line in handle:
        line = line.strip()
        if line.startswith("{"):
            events.append(json.loads(line))
if len(events) < 3:
    raise SystemExit(f"FAIL Kafka 有效 CloudEvent 不足: {len(events)}")
for event in events:
    if event.get("type") != "tcgp.compliance.result.v1":
        raise SystemExit(f"FAIL 事件类型错误: {event.get('type')}")
    data = event.get("data", {})
    for field in ("tenant_id", "region_id", "device_id_hash", "verdict", "risk_level", "rule_version", "evaluated_at"):
        if not data.get(field):
            raise SystemExit(f"FAIL 事件缺少 {field}")
    payload = json.dumps(event, ensure_ascii=False)
    for forbidden in ("00:11:22:33:44:55", "10.20.30.40"):
        if forbidden in payload:
            raise SystemExit(f"FAIL Kafka 事件包含 L3 明文: {forbidden}")
print(f"PASS 区域库结果/Outbox/Kafka 契约与脱敏验证，样本={len(events)}")
PY

echo "PASS 持久化投递 results=${result_count} published=${published_count} unpublished=${unpublished_count}"
