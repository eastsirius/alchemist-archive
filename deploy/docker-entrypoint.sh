#!/bin/sh
set -eu

DATA_DIR="${DATA_DIR:-/data}"
BACKUP_ROOT="${BACKUP_ROOT:-$DATA_DIR/backups}"

if [ "$(id -u)" = "0" ]; then
    mkdir -p "$DATA_DIR"
    chown archive:archive "$DATA_DIR" 2>/dev/null || true
    mkdir -p "$BACKUP_ROOT" 2>/dev/null || true
    chown archive:archive "$BACKUP_ROOT" 2>/dev/null || true

    if [ -n "${APP_SOCKET:-}" ]; then
        SOCKET_DIR="$(dirname "$APP_SOCKET")"
        mkdir -p "$SOCKET_DIR" 2>/dev/null || true
        chown archive:archive "$SOCKET_DIR" 2>/dev/null || true
    fi

    exec su-exec archive:archive "$@"
fi

exec "$@"
