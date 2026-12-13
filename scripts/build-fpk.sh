#!/usr/bin/env bash
# 使用 fnpack 打包飞牛应用（本地调试，不签名）。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=env.sh
source "$SCRIPT_DIR/env.sh"

ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
VERSION="$(tr -d '[:space:]' < "$ROOT/VERSION")"

"$SCRIPT_DIR/check-version.sh"

cd "$ROOT"
chmod +x deploy/fnos/cmd/* 2>/dev/null || true
fnpack build --directory deploy/fnos --nosign

OUTPUT="$(ls -t "$ROOT"/*.fpk "$ROOT"/deploy/fnos/*.fpk 2>/dev/null | head -1 || true)"
if [ -z "$OUTPUT" ]; then
    echo "未找到 fnpack 生成的 .fpk 文件" >&2
    exit 1
fi

mkdir -p "$ROOT/dist"
TARGET="$ROOT/dist/alchemist-archive-$VERSION.fpk"
mv "$OUTPUT" "$TARGET"
echo "应用包: $TARGET"
