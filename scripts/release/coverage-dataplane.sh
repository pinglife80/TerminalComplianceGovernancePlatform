#!/usr/bin/env bash
# 在一次性 PostgreSQL 中验证数据面核心域覆盖率（真实迁移与正确数据库角色）。
# 核心域口径：detection、query、enforcement、alerting、ingest、pipeline、normalize、identity、l3。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
POSTGRES_IMAGE="${POSTGRES_IMAGE:-postgres:16-alpine}"
FLYWAY_IMAGE="${FLYWAY_IMAGE:-flyway/flyway:10.20.1}"
DB_CONTAINER="tcgp-coverage-$$"
DB_USER="tcgp"
DB_PASSWORD="coverage-test-only"
THRESHOLD="${COVERAGE_THRESHOLD:-70}"

command -v docker >/dev/null 2>&1 || {
  echo "FAIL 缺少 docker，无法执行覆盖率验证" >&2
  exit 1
}
docker info >/dev/null 2>&1 || {
  echo "FAIL Docker daemon 不可用，无法执行覆盖率验证" >&2
  exit 1
}

TMP_DIR="$(mktemp -d)"
cleanup() {
  docker rm -f "${DB_CONTAINER}" >/dev/null 2>&1 || true
  rm -rf "${TMP_DIR}"
}
trap cleanup EXIT

docker run --detach --name "${DB_CONTAINER}" \
  --env POSTGRES_USER="${DB_USER}" \
  --env POSTGRES_PASSWORD="${DB_PASSWORD}" \
  --env POSTGRES_DB=tcgp_coverage \
  --publish 127.0.0.1::5432 \
  "${POSTGRES_IMAGE}" >/dev/null

ready=0
for _ in $(seq 1 60); do
  if docker exec "${DB_CONTAINER}" pg_isready -U "${DB_USER}" -d tcgp_coverage >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 1
done
if [[ "${ready}" != "1" ]]; then
  echo "FAIL PostgreSQL 未在 60 秒内就绪" >&2
  exit 1
fi

PORT="$(docker port "${DB_CONTAINER}" 5432/tcp | head -n 1 | awk -F: '{print $NF}')"
if [[ -z "${PORT}" ]]; then
  echo "FAIL 无法获取临时 PostgreSQL 端口" >&2
  exit 1
fi

# 初始化阶段会先启动临时实例再关闭，pg_isready 可能命中临时实例；需等待正式实例稳定可查询。
psql_ready=0
for _ in $(seq 1 60); do
  if docker exec "${DB_CONTAINER}" psql -U "${DB_USER}" -d tcgp_coverage -Atqc 'SELECT 1' >/dev/null 2>&1; then
    sleep 2
    if docker exec "${DB_CONTAINER}" psql -U "${DB_USER}" -d tcgp_coverage -Atqc 'SELECT 1' >/dev/null 2>&1; then
      psql_ready=1
      break
    fi
  fi
  sleep 1
done
if [[ "${psql_ready}" != "1" ]]; then
  echo "FAIL PostgreSQL 初始化后未稳定可用" >&2
  exit 1
fi

docker exec -i "${DB_CONTAINER}" psql -U "${DB_USER}" -d tcgp_coverage -v ON_ERROR_STOP=1 \
  < "${ROOT_DIR}/data-plane/tests/init_roles.sql" >/dev/null

docker run --rm --network host \
  --volume "${ROOT_DIR}/data-plane/migrations:/flyway/migrations:ro" \
  "${FLYWAY_IMAGE}" \
  -locations=filesystem:/flyway/migrations \
  -url="jdbc:postgresql://127.0.0.1:${PORT}/tcgp_coverage" \
  -user=tcgp_migrate -password=tcgp_migrate_dev_only \
  -connectRetries=10 -validateOnMigrate=true migrate >/dev/null

DSN_MIGRATE="postgres://tcgp_migrate:tcgp_migrate_dev_only@127.0.0.1:${PORT}/tcgp_coverage?sslmode=disable"
DSN_APP="postgres://tcgp_app:tcgp_app_dev_only@127.0.0.1:${PORT}/tcgp_coverage?sslmode=disable"

cd "${ROOT_DIR}/data-plane"
run_go_test() {
  local profile="$1"
  shift
  local log="${TMP_DIR}/$(basename "${profile}").log"
  if ! "$@" >"${log}" 2>&1; then
    echo "FAIL go test 失败（coverage profile: ${profile}）:" >&2
    cat "${log}" >&2
    exit 1
  fi
}
TEST_POSTGRES_DSN="${DSN_MIGRATE}" run_go_test "${TMP_DIR}/dq.out" \
  go test -count=1 -covermode=atomic -coverprofile="${TMP_DIR}/dq.out" \
  ./internal/detection ./internal/query
TEST_POSTGRES_DSN="${DSN_APP}" run_go_test "${TMP_DIR}/ei.out" \
  go test -count=1 -covermode=atomic -coverprofile="${TMP_DIR}/ei.out" \
  ./internal/enforcement ./internal/alerting ./internal/ingest/... ./internal/pipeline
run_go_test "${TMP_DIR}/rest.out" \
  go test -count=1 -covermode=atomic -coverprofile="${TMP_DIR}/rest.out" \
  ./internal/identity ./internal/normalize ./internal/l3 ./internal/health ./internal/metrics ./internal/observability

python3 - "${TMP_DIR}" "${THRESHOLD}" <<'PY'
import json
import sys
from collections import defaultdict
from pathlib import Path

tmp = Path(sys.argv[1])
threshold = float(sys.argv[2])
core_packages = ["detection", "query", "enforcement", "alerting", "ingest", "pipeline", "normalize", "identity", "l3"]

blocks = {}
for name in ("dq.out", "ei.out", "rest.out"):
    path = tmp / name
    if not path.is_file():
        raise SystemExit(f"FAIL 缺少覆盖率数据文件: {path}")
    for line in path.read_text(encoding="utf-8").splitlines():
        if not line or line.startswith("mode:"):
            continue
        location, statements, count = line.rsplit(" ", 2)
        previous = blocks.get(location, (0, 0))
        blocks[location] = (int(statements), max(previous[1], int(count)))

by_package = defaultdict(lambda: [0, 0])
for location, (statements, count) in blocks.items():
    relative = location.split("/internal/", 1)[1]
    package = relative.split("/", 1)[0]
    by_package[package][0] += statements
    if count > 0:
        by_package[package][1] += statements

summary = {}
failures = []
for package in core_packages:
    total, covered = by_package.get(package, [0, 0])
    if total == 0:
        failures.append(f"缺少核心包覆盖率数据: {package}")
        continue
    percent = covered / total * 100
    summary[package] = {"covered": covered, "statements": total, "percent": round(percent, 2)}
    marker = "PASS" if percent >= threshold else "FAIL"
    print(f"{marker} {package:12s} {percent:6.2f}% ({covered}/{total})")
    if percent < threshold:
        failures.append(f"{package} 覆盖率 {percent:.2f}% 低于 {threshold:.0f}%")

core_total = sum(item["statements"] for item in summary.values())
core_covered = sum(item["covered"] for item in summary.values())
core_percent = core_covered / core_total * 100 if core_total else 0
print(f"数据面核心域合计（真实加权语句覆盖）: {core_percent:.2f}% ({core_covered}/{core_total})")
if core_percent < threshold:
    failures.append(f"数据面核心域合计覆盖率 {core_percent:.2f}% 低于 {threshold:.0f}%")
if failures:
    print("FAIL " + "; ".join(failures), file=sys.stderr)
    raise SystemExit(1)
print(f"PASS 数据面核心域覆盖率全部达到 ≥{threshold:.0f}%（不排除核心文件、不跨分组拼接口径）")
PY
