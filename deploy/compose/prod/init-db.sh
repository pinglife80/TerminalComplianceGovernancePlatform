#!/bin/sh
# 形态 D 数据库初始化：幂等创建迁移/应用角色与 tcgp_control、tcgp_data 数据库。
# 仅通过 Docker secret 文件读取口令，不输出口令、不把口令写入命令参数。
set -eu

PGHOST="${PGHOST:-postgres}"
PGPORT="${PGPORT:-5432}"
PGUSER="${PGUSER:-postgres}"
PGPASSWORD_FILE="${PGPASSWORD_FILE:-/run/secrets/postgres_admin_password}"
DB_MIGRATE_PASSWORD_FILE="${DB_MIGRATE_PASSWORD_FILE:-/run/secrets/db_migrate_password}"
DB_APP_PASSWORD_FILE="${DB_APP_PASSWORD_FILE:-/run/secrets/db_app_password}"
export PGHOST PGPORT PGUSER

fail() {
  echo "FAIL $*" >&2
  exit 1
}

for file in "$PGPASSWORD_FILE" "$DB_MIGRATE_PASSWORD_FILE" "$DB_APP_PASSWORD_FILE"; do
  [ -s "$file" ] || fail "secret 文件不存在或为空: $file"
done

PGPASSWORD="$(cat "$PGPASSWORD_FILE")"
MIGRATE_PASSWORD="$(cat "$DB_MIGRATE_PASSWORD_FILE")"
APP_PASSWORD="$(cat "$DB_APP_PASSWORD_FILE")"
export PGPASSWORD

for password in "$MIGRATE_PASSWORD" "$APP_PASSWORD"; do
  [ "${#password}" -ge 16 ] || fail "数据库角色口令长度必须至少 16 字符"
done
[ "$MIGRATE_PASSWORD" != "$APP_PASSWORD" ] || fail "迁移角色与应用角色必须使用不同口令"

psql --no-password --username "$PGUSER" --dbname postgres \
  --set=ON_ERROR_STOP=1 \
  --set=migrate_pw="$MIGRATE_PASSWORD" \
  --set=app_pw="$APP_PASSWORD" <<'SQL'
SELECT format('CREATE ROLE tcgp_migrate LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD %L', :'migrate_pw')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'tcgp_migrate') \gexec
SELECT format('ALTER ROLE tcgp_migrate WITH LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD %L', :'migrate_pw') \gexec
SELECT format('CREATE ROLE tcgp_app LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD %L', :'app_pw')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'tcgp_app') \gexec
SELECT format('ALTER ROLE tcgp_app WITH LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD %L', :'app_pw') \gexec
SELECT 'CREATE DATABASE tcgp_control OWNER tcgp_migrate'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'tcgp_control') \gexec
SELECT 'CREATE DATABASE tcgp_data OWNER tcgp_migrate'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'tcgp_data') \gexec
SQL

for database in tcgp_control tcgp_data; do
  psql --no-password --username "$PGUSER" --dbname "$database" --set=ON_ERROR_STOP=1 <<'SQL'
DO $$
BEGIN
    EXECUTE format('GRANT CONNECT, TEMPORARY ON DATABASE %I TO tcgp_migrate', current_database());
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO tcgp_app', current_database());
END $$;
GRANT USAGE, CREATE ON SCHEMA public TO tcgp_migrate;
GRANT USAGE ON SCHEMA public TO tcgp_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO tcgp_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO tcgp_app;
ALTER DEFAULT PRIVILEGES FOR ROLE tcgp_migrate IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO tcgp_app;
ALTER DEFAULT PRIVILEGES FOR ROLE tcgp_migrate IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO tcgp_app;
SQL
done

echo "PASS 数据库角色与 tcgp_control/tcgp_data 初始化完成（仅输出检查结果，不输出凭证）"
