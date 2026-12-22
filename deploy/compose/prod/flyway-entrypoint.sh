#!/bin/sh
# 从 Docker secret 读取 Flyway 口令后执行；避免在 compose 中写明文口令。
set -eu

if [ -n "${FLYWAY_PASSWORD_FILE:-}" ]; then
  [ -s "${FLYWAY_PASSWORD_FILE}" ] || {
    echo "FAIL FLYWAY_PASSWORD_FILE 不存在或为空: ${FLYWAY_PASSWORD_FILE}" >&2
    exit 1
  }
  FLYWAY_PASSWORD="$(cat "${FLYWAY_PASSWORD_FILE}")"
  export FLYWAY_PASSWORD
fi

exec /flyway/flyway "$@"
