#!/usr/bin/env bash
# 为构建环境准备便携工具链与缓存目录。
set -euo pipefail

TOOLCHAIN_ROOT="${TOOLCHAIN_ROOT:-/data/fnos/toolchains}"
CACHE_ROOT="${CACHE_ROOT:-/data/fnos/cache}"

if [ -d "$TOOLCHAIN_ROOT" ]; then
    export PATH="$TOOLCHAIN_ROOT/go/bin:$TOOLCHAIN_ROOT/node/bin:$TOOLCHAIN_ROOT:$PATH"
    export GOPATH="${GOPATH:-$CACHE_ROOT/gopath}"
    export GOMODCACHE="${GOMODCACHE:-$CACHE_ROOT/gomod}"
    export GOCACHE="${GOCACHE:-$CACHE_ROOT/gocache}"
    export npm_config_cache="${npm_config_cache:-$CACHE_ROOT/npm}"
fi

export GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"
