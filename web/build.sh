#!/usr/bin/env bash
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
arch="$(uname -m)"
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
esac
if [[ -n "${ISOMETATLAS_BUILD_ROOT:-}" ]]; then
  mkdir -p "$ISOMETATLAS_BUILD_ROOT"
  build_root="$(cd "$ISOMETATLAS_BUILD_ROOT" && pwd)"
elif [[ "$(uname -s)" == "Darwin" ]]; then
  build_root="$HOME/Library/Caches/IsoMetAtlas-build/macos-$arch"
else
  build_root="${XDG_CACHE_HOME:-$HOME/.cache}/IsoMetAtlas-build/linux-$arch"
fi
work="$build_root/web-src"
dist="$build_root/web-dist"
release_dist="$build_root/web-release-dist"
mkdir -p "$work"

# Build in the platform root; never install node_modules in the synced tree.
rsync -a --delete --exclude node_modules --exclude dist "$here/" "$work/"

cd "$work"
npm ci --no-audit --no-fund
npm test
npm run build

rm -rf "$dist"
cp -R "$work/dist" "$dist"
echo "Built web UI (dev/demo): $dist"

npm run build:release
rm -rf "$release_dist"
cp -R "$work/dist" "$release_dist"
echo "Built web UI (release, no legacy/demo): $release_dist"
