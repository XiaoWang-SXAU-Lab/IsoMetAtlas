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
target_dir="$build_root/cargo-target"
bin_dir="$build_root/bin"
mkdir -p "$target_dir" "$bin_dir"

export CARGO_TARGET_DIR="$target_dir"
echo "Cargo target: $target_dir"

cd "$here"
cargo test --locked
cargo build --release --locked

cp "$target_dir/release/imat-engine" "$bin_dir/imat-engine"
echo "Built $bin_dir/imat-engine"
