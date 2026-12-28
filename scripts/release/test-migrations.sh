#!/usr/bin/env bash
# 在一次性 Docker PostgreSQL 中验证角色空库迁移、重复执行与表隔离。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
MIGRATIONS_ROOT="${ROOT_DIR}/deploy/helm/tcgp/files/migrations"
POSTGRES_IMAGE="${POSTGRES_IMAGE:-postgres:16-alpine}"
FLYWAY_IMAGE="${FLYWAY_IMAGE:-flyway/flyway:10.20.1}"
DB_CONTAINER="tcgp-migration-test-$$"
DB_USER="tcgp"
DB_PASSWORD="migration-test-only"

command -v docker >/dev/null 2>&1 || {
  echo "FAIL 缺少 docker，无法执行空库迁移测试" >&2
  exit 1
}
docker info >/dev/null 2>&1 || {
  echo "FAIL Docker daemon 不可用，无法执行空库迁移测试" >&2
  exit 1
}

cleanup() {
  docker rm -f "${DB_CONTAINER}" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker run --detach --name "${DB_CONTAINER}" \
  --env POSTGRES_USER="${DB_USER}" \
  --env POSTGRES_PASSWORD="${DB_PASSWORD}" \
  --env POSTGRES_DB=postgres \
  "${POSTGRES_IMAGE}" >/dev/null

ready=0
for _ in $(seq 1 60); do
  if docker exec "${DB_CONTAINER}" pg_isready -U "${DB_USER}" -d postgres >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 1
done
if [[ "${ready}" != "1" ]]; then
  echo "FAIL PostgreSQL 未在 60 秒内心跳就绪" >&2
  exit 1
fi

for database in tcgp_control tcgp_data; do
  docker exec "${DB_CONTAINER}" psql -U "${DB_USER}" -d postgres \
    -v ON_ERROR_STOP=1 -c "CREATE DATABASE ${database}" >/dev/null
done

migrate_twice() {
  local role="$1" database="$2" pass
  for pass in 1 2; do
    echo "==> ${role} 空库/重复迁移第 ${pass} 次"
    docker run --rm --network "container:${DB_CONTAINER}" \
      --volume "${MIGRATIONS_ROOT}/${role}:/flyway/sql:ro" \
      --env "FLYWAY_URL=jdbc:postgresql://127.0.0.1:5432/${database}" \
      --env "FLYWAY_USER=${DB_USER}" \
      --env "FLYWAY_PASSWORD=${DB_PASSWORD}" \
      "${FLYWAY_IMAGE}" \
      -locations=filesystem:/flyway/sql \
      -connectRetries=10 \
      -validateOnMigrate=true \
      migrate
  done
}

assert_table() {
  local database="$1" table="$2" expected="$3" actual
  actual="$(docker exec "${DB_CONTAINER}" psql -U "${DB_USER}" -d "${database}" \
    -Atqc "SELECT to_regclass('public.${table}') IS NOT NULL")"
  if [[ "${actual}" != "${expected}" ]]; then
    echo "FAIL ${database}.${table} 存在性=${actual}，预期=${expected}" >&2
    exit 1
  fi
}

assert_migration_count() {
  local database="$1" expected="$2" actual
  actual="$(docker exec "${DB_CONTAINER}" psql -U "${DB_USER}" -d "${database}" \
    -Atqc "SELECT count(*) FROM flyway_schema_history WHERE success")"
  if [[ "${actual}" != "${expected}" ]]; then
    echo "FAIL ${database} 成功迁移数=${actual}，预期=${expected}" >&2
    exit 1
  fi
}

assert_column() {
  local database="$1" table="$2" column="$3" expected="$4" actual
  actual="$(docker exec "${DB_CONTAINER}" psql -U "${DB_USER}" -d "${database}" \
    -Atqc "SELECT EXISTS (SELECT 1 FROM information_schema.columns
      WHERE table_schema = 'public' AND table_name = '${table}' AND column_name = '${column}')")"
  if [[ "${actual}" != "${expected}" ]]; then
    echo "FAIL ${database}.${table}.${column} 存在性=${actual}，预期=${expected}" >&2
    exit 1
  fi
}

migrate_twice control-plane tcgp_control
migrate_twice data-plane tcgp_data

assert_migration_count tcgp_control 27
assert_migration_count tcgp_data 38
assert_column tcgp_control portal_config notification_templates t
assert_column tcgp_control portal_config glossary t
assert_column tcgp_control portal_config_version status t
assert_column tcgp_control policy rollout_mode t
assert_column tcgp_control policy canary_percent t
assert_column tcgp_control audit_record session_id t
assert_column tcgp_control audit_record changed_fields t
assert_column tcgp_control rule_release_approval approval_id t
assert_column tcgp_control rule_release_approval comment t
assert_column tcgp_control api_idempotency_claim fingerprint t
assert_column tcgp_control api_idempotency_claim lease_until t
assert_column tcgp_control config_region_state rollout_summary t
assert_column tcgp_data alert action_type t
assert_column tcgp_data compliance_result cost_ms t
assert_column tcgp_data device merged_into t
assert_column tcgp_data device mac_score t
assert_column tcgp_data device open_ports t
assert_column tcgp_data compliance_result risk_score t
assert_column tcgp_data compliance_result risk_contribution t
assert_column tcgp_data alert_event seq t
assert_column tcgp_data device device_group t
assert_column tcgp_data compliance_result device_group t
assert_column tcgp_data action device_group t
assert_column tcgp_data alert device_group t
assert_column tcgp_control compliance_result cost_ms f
assert_column tcgp_control compliance_result risk_score f
assert_column tcgp_control device open_ports f

ACTION_TYPE_CHECK="$(docker exec "${DB_CONTAINER}" psql -U "${DB_USER}" -d tcgp_data -Atqc \
  "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = 'action_action_type_check'")"
if [[ "${ACTION_TYPE_CHECK}" != *RATE_LIMIT* ]]; then
  echo "FAIL data-plane action.action_type 约束未包含 RATE_LIMIT" >&2
  exit 1
fi

for table in rule_version rule_release rule_release_approval api_idempotency_claim audit_record audit_chain_anchor audit_pending_event region_audit_anchor report_snapshot report_subscription report_subscription_run emergency_stop emergency_mode node node_registration_token tenant region config_version policy policy_binding policy_version policy_region_state compliance_standard compliance_clause compliance_rule_template compliance_profile compliance_profile_version model_version model_routing model_drift_record release_freeze_state portal_config portal_config_version; do
  assert_table tcgp_control "${table}" t
done
for table in device outbox compliance_result action_dead_letter ingest_dead_letter audit_archive_index audit_archive_anchor audit_archive_deletion_proof false_positive_review rule_sample improvement_item admission_state list list_entry list_version_key list_import_report alert_maintenance_window alert_suppression_rule datasource collection_task collection_task_run device_merge_history device_config_snapshot fingerprint_rule fingerprint_review ip_pool device_identity_conflict alert_occurrence; do
  assert_table tcgp_control "${table}" f
done

for table in device outbox compliance_result action_dead_letter ingest_dead_letter audit_record audit_archive_index audit_archive_anchor audit_archive_deletion_proof false_positive_review rule_sample improvement_item admission_state list list_entry list_version_key list_import_report alert_maintenance_window alert_suppression_rule datasource collection_task collection_task_run device_merge_history device_config_snapshot fingerprint_rule fingerprint_review ip_pool device_identity_conflict alert_occurrence; do
  assert_table tcgp_data "${table}" t
done
for table in rule_version rule_release rule_release_approval api_idempotency_claim audit_chain_anchor audit_pending_event region_audit_anchor report_snapshot report_subscription report_subscription_run emergency_stop emergency_mode node node_registration_token tenant region config_version policy policy_binding policy_version policy_region_state compliance_standard compliance_clause compliance_rule_template compliance_profile compliance_profile_version model_version model_routing model_drift_record release_freeze_state portal_config portal_config_version; do
  assert_table tcgp_data "${table}" f
done

echo "PASS control-plane/data-plane 空库迁移执行两次，角色表隔离且迁移数保持 27/38"
