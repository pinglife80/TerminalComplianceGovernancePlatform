#!/bin/sh
# 控制面生产入口：将 Docker secret 文件注入环境变量后启动原始命令。
set -eu

if [ -f /run/secrets/db_app_password ]; then
  CONTROL_PLANE_DB_PASSWORD="$(cat /run/secrets/db_app_password)"
  export CONTROL_PLANE_DB_PASSWORD
fi

if [ -f /run/secrets/oidc_client_secret ]; then
  OIDC_SECRET="$(cat /run/secrets/oidc_client_secret)"
  if [ -n "${OIDC_SECRET}" ]; then
    AUTH_OIDC_CLIENT_SECRET="${OIDC_SECRET}"
    export AUTH_OIDC_CLIENT_SECRET
  fi
fi

if [ -s /run/secrets/break_glass_credential ]; then
  BREAK_GLASS_CREDENTIAL_FILE=/run/secrets/break_glass_credential
  export BREAK_GLASS_CREDENTIAL_FILE
fi

exec "$@"
