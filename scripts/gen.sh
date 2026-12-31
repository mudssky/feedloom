#!/usr/bin/env bash
set -euo pipefail

# Codegen 闭环入口：从 OpenAPI 契约与 SQL 查询生成强类型 Go 代码。
# 传 --check 时用于 QA/CI 检查生成物是否与契约同步（禁止手改生成物）。
CHECK=false
if [[ "${1:-}" == "--check" ]]; then
  CHECK=true
fi

mkdir -p internal/api/oapigen internal/store/sqlcgen

go tool oapi-codegen -config api/oapi-codegen.yaml api/openapi.yaml
go tool sqlc generate -f sqlc.yaml

if [[ "$CHECK" == "true" ]]; then
  git diff --exit-code -- internal/api/oapigen internal/store/sqlcgen
fi
