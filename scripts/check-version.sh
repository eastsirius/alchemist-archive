#!/usr/bin/env bash
# 校验 VERSION、manifest、package.json 的版本一致性。
#
# fnpack 只接受 x.y.z[-r]（r 为整数）。当前版本 0.1.0-6 直接兼容；
# 若未来使用 1.2.3-alpha.4 形式，会在 manifest 中映射为 1.2.3-4。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=env.sh
source "$SCRIPT_DIR/env.sh"

ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
VERSION="$(tr -d '[:space:]' < "$ROOT/VERSION")"
MANIFEST_VERSION="$(awk -F= '$1 == "version" { print $2 }' "$ROOT/deploy/fnos/manifest" | tr -d '[:space:]')"
PACKAGE_VERSION="$(node -p "require('$ROOT/web/package.json').version")"

EXPECTED_MANIFEST="$VERSION"
if [[ "$VERSION" =~ ^([0-9]+\.[0-9]+\.[0-9]+)-alpha\.([0-9]+)$ ]]; then
    EXPECTED_MANIFEST="${BASH_REMATCH[1]}-${BASH_REMATCH[2]}"
fi

if [ "$VERSION" != "$PACKAGE_VERSION" ] || [ "$EXPECTED_MANIFEST" != "$MANIFEST_VERSION" ]; then
    echo "版本不一致：" >&2
    echo "  VERSION                    = $VERSION" >&2
    echo "  package.json               = $PACKAGE_VERSION" >&2
    echo "  manifest                   = $MANIFEST_VERSION" >&2
    echo "  manifest（期望映射值）     = $EXPECTED_MANIFEST" >&2
    exit 1
fi

echo "版本一致: $VERSION (manifest: $MANIFEST_VERSION)"
