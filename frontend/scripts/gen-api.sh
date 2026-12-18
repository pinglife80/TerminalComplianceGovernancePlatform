#!/usr/bin/env bash
# 由 contracts/openapi 生成前端 TypeScript 类型。生成物不入库（见 .gitignore）。
set -euo pipefail
cd "$(dirname "$0")/.."

out="src/api/generated"
rm -rf "$out"
mkdir -p "$out"

shopt -s nullglob
files=(../contracts/openapi/*.yaml)
if [ ${#files[@]} -eq 0 ]; then
  echo "ERROR: contracts/openapi 下未找到 OpenAPI 契约"
  exit 1
fi

for file in "${files[@]}"; do
  name="$(basename "$file" .yaml)"
  openapi-typescript "$file" -o "$out/$name.d.ts"
done

echo "PASS 生成 ${#files[@]} 份 OpenAPI 类型到 frontend/$out"
