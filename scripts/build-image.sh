#!/usr/bin/env bash
# 构建 Docker 镜像并导出 tar 包。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=env.sh
source "$SCRIPT_DIR/env.sh"

ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
VERSION="$(tr -d '[:space:]' < "$ROOT/VERSION")"
IMAGE="${ARCHIVE_IMAGE:-ghcr.io/eastsirius/alchemist-archive:$VERSION}"

NODE_IMAGE="${NODE_IMAGE:-docker.m.daocloud.io/library/node:24-alpine}"
GO_IMAGE="${GO_IMAGE:-docker.m.daocloud.io/library/golang:1.26-alpine}"
RUNTIME_IMAGE="${RUNTIME_IMAGE:-docker.m.daocloud.io/library/alpine:3.22}"

docker build \
    --build-arg NODE_IMAGE="$NODE_IMAGE" \
    --build-arg GO_IMAGE="$GO_IMAGE" \
    --build-arg RUNTIME_IMAGE="$RUNTIME_IMAGE" \
    --build-arg VERSION="$VERSION" \
    -t "$IMAGE" \
    "$ROOT"

mkdir -p "$ROOT/bin"
TAR_PATH="$ROOT/bin/alchemist-archive-$VERSION.tar"
docker save "$IMAGE" -o "$TAR_PATH"

echo "镜像: $IMAGE"
echo "导出: $TAR_PATH"
