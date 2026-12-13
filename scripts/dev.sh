#!/usr/bin/env bash
# 本地开发：Vite 开发服务器 + standalone 后端。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=env.sh
source "$SCRIPT_DIR/env.sh"

ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
DATA_DIR="${DEV_DATA_DIR:-$ROOT/.data/dev}"
mkdir -p "$DATA_DIR"

cd "$ROOT/web"
if [ ! -d node_modules ]; then
    npm install --no-audit --no-fund
fi
npm run dev &
WEB_PID=$!

cd "$ROOT"
APP_MODE=standalone \
DATA_DIR="$DATA_DIR" \
HTTP_ADDR=127.0.0.1:8080 \
LOG_LEVEL=debug \
LOG_FORMAT=text \
go run ./cmd/server &
API_PID=$!

cleanup() {
    kill "$WEB_PID" "$API_PID" 2>/dev/null || true
}
trap cleanup INT TERM EXIT

echo "前端: http://127.0.0.1:5173"
echo "后端: http://127.0.0.1:8080"
wait
