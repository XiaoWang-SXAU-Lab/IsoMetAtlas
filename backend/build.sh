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
bin_dir="$build_root/bin"
mkdir -p "$bin_dir"

cd "$here"
go test ./...
go build -trimpath -o "$bin_dir/isometatlas-api" ./cmd/isometatlas-api
echo "Built $bin_dir/isometatlas-api"
