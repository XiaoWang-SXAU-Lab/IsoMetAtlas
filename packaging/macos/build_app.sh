#!/usr/bin/env bash
# Build the macOS IsoMetAtlas.app + DMG from already-built native artifacts:
#   $BUILD_ROOT/bin/isometatlas-api
#   $BUILD_ROOT/bin/imat-engine
#   $BUILD_ROOT/web-release-dist
#   $OPENMS_ROOT (native OpenMS 3.6.0 bundle)
# Staging and output stay under $BUILD_ROOT (outside the synced repo tree).
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$here/../.." && pwd)"
arch="$(uname -m)"
build_root="${ISOMETATLAS_BUILD_ROOT:-$HOME/Library/Caches/IsoMetAtlas-build/macos-$arch}"
openms_root="${ISOMETATLAS_OPENMS_ROOT:-$HOME/Library/Caches/IsoMetAtlas/openms-3.6.0}"
output_dir=""
make_dmg=1
skip_sign=0

usage() {
  cat <<'EOF'
Usage: packaging/macos/build_app.sh [options]

Options:
  --build-root DIR     Build root containing bin/ and web-release-dist
                       (default: $ISOMETATLAS_BUILD_ROOT or ~/Library/Caches/IsoMetAtlas-build/macos-<arch>)
  --openms-root DIR    Native OpenMS 3.6.0 bundle (default: ~/Library/Caches/IsoMetAtlas/openms-3.6.0)
  --output-dir DIR     Output directory for IsoMetAtlas.app + DMG
                       (default: <build-root>/dist)
  --no-dmg             Build only IsoMetAtlas.app, skip DMG creation
  --skip-sign          Skip ad-hoc codesigning of the app
  -h, --help           Show this help

Environment:
  ISOMETATLAS_CODESIGN_IDENTITY   codesign identity (default: "-" ad-hoc)
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --build-root) build_root="$2"; shift 2 ;;
    --openms-root) openms_root="$2"; shift 2 ;;
    --output-dir) output_dir="$2"; shift 2 ;;
    --no-dmg) make_dmg=0; shift ;;
    --skip-sign) skip_sign=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage >&2; exit 2 ;;
  esac
done

if [ -z "$output_dir" ]; then output_dir="$build_root/dist"; fi
version="$(tr -d '[:space:]' < "$repo_root/VERSION")"
api_bin="$build_root/bin/isometatlas-api"
engine_bin="$build_root/bin/imat-engine"
web_dist="$build_root/web-release-dist"
stage_root="$build_root/app-stage"
app="$stage_root/IsoMetAtlas.app"
dmg="$output_dir/IsoMetAtlas-$version-$arch.dmg"

fail() { echo "build_app: $*" >&2; exit 1; }

[ -x "$api_bin" ] || fail "missing API binary: $api_bin (run ./backend/build.sh)"
[ -x "$engine_bin" ] || fail "missing engine binary: $engine_bin (run ./engine/build.sh)"
[ -f "$web_dist/index.html" ] || fail "missing release web bundle: $web_dist/index.html (run ./web/build.sh)"
[ -x "$openms_root/bin/FeatureFinderMetabo" ] || fail "missing native OpenMS bundle: $openms_root"
[ -d "$openms_root/lib" ] || fail "missing OpenMS lib directory: $openms_root/lib"
[ -d "$repo_root/configs/relations" ] || fail "missing relation configs: $repo_root/configs/relations"
if grep -q "src/main.js" "$web_dist/index.html"; then
  fail "web-release-dist looks like a dev build (index.html references /src/main.js)"
fi

if grep -rIl "P01092\|CP26086\|isometatlas.workbench.real.v1" "$web_dist" >/dev/null 2>&1; then
  fail "web-release-dist contains legacy/demo fixture markers; refusing to package"
fi

rm -rf "$stage_root"
mkdir -p "$stage_root" "$output_dir"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources/licenses/web" "$app/Contents/Resources/licenses/openms"

echo "Staging IsoMetAtlas.app ($version, $arch)..."
ditto "$api_bin" "$app/Contents/MacOS/isometatlas-api"
ditto "$engine_bin" "$app/Contents/MacOS/imat-engine"
# Repo files may live on a synced/network volume where ditto can stall; use
# rsync/cp for small repository sources and ditto for local build artifacts.
rsync -a "$here/launcher.sh" "$app/Contents/MacOS/IsoMetAtlas"
chmod 0755 "$app/Contents/MacOS/IsoMetAtlas" "$app/Contents/MacOS/isometatlas-api" "$app/Contents/MacOS/imat-engine"

ditto "$web_dist" "$app/Contents/Resources/web-dist"
mkdir -p "$app/Contents/Resources/configs/relations"
rsync -a "$repo_root/configs/relations/" "$app/Contents/Resources/configs/relations/"
mkdir -p "$app/Contents/Resources/openms"
ditto "$openms_root" "$app/Contents/Resources/openms"

# Licenses and notices travel with the app.
cp "$repo_root/LICENSE" "$app/Contents/Resources/licenses/LICENSE"
cp "$repo_root/THIRD_PARTY_NOTICES.md" "$app/Contents/Resources/licenses/THIRD_PARTY_NOTICES.md"
cp "$repo_root/README.md" "$app/Contents/Resources/licenses/README.md"
if [ -d "$openms_root/share/OpenMS/LICENSES" ]; then
  ditto "$openms_root/share/OpenMS/LICENSES" "$app/Contents/Resources/licenses/openms/OpenMS-LICENSES"
fi
if [ -d "$openms_root/share/OpenMS/THIRDPARTY" ]; then
  ditto "$openms_root/share/OpenMS/THIRDPARTY" "$app/Contents/Resources/licenses/openms/THIRDPARTY"
fi
if [ -f "$openms_root/share/OpenMS/THIRD-PARTY-NOTICES.txt" ]; then
  cp "$openms_root/share/OpenMS/THIRD-PARTY-NOTICES.txt" "$app/Contents/Resources/licenses/openms/THIRD-PARTY-NOTICES.txt"
fi
if [ -d "$openms_root/share/licenses" ]; then
  ditto "$openms_root/share/licenses" "$app/Contents/Resources/licenses/openms/share-licenses"
fi

# App icon (best effort via built-in sips/iconutil).
icon_src="$repo_root/web/public/isometatlas-icon.png"
if [ -f "$icon_src" ] && command -v sips >/dev/null 2>&1 && command -v iconutil >/dev/null 2>&1; then
  iconset="$stage_root/AppIcon.iconset"
  rm -rf "$iconset"
  mkdir -p "$iconset"
  for size in 16 32 128 256 512; do
    sips -z "$size" "$size" "$icon_src" --out "$iconset/icon_${size}x${size}.png" >/dev/null
    sips -z "$((size * 2))" "$((size * 2))" "$icon_src" --out "$iconset/icon_${size}x${size}@2x.png" >/dev/null
  done
  if iconutil -c icns "$iconset" -o "$app/Contents/Resources/app-icon.icns" >/dev/null 2>&1; then
    :
  else
    echo "build_app: warning: iconutil failed; continuing without app icon" >&2
  fi
fi

cat > "$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>IsoMetAtlas</string>
  <key>CFBundleDisplayName</key><string>IsoMetAtlas</string>
  <key>CFBundleIdentifier</key><string>org.isometatlas.app</string>
  <key>CFBundleVersion</key><string>$version</string>
  <key>CFBundleShortVersionString</key><string>$version</string>
  <key>CFBundleExecutable</key><string>IsoMetAtlas</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleIconFile</key><string>app-icon</string>
  <key>LSMinimumSystemVersion</key><string>12.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSHumanReadableCopyright</key><string>IsoMetAtlas contributors. Apache-2.0 application code; bundled third-party licenses in Resources/licenses.</string>
</dict>
</plist>
EOF

if [ "$skip_sign" != "1" ] && command -v codesign >/dev/null 2>&1; then
  identity="${ISOMETATLAS_CODESIGN_IDENTITY:--}"
  echo "Codesigning IsoMetAtlas.app (identity: $identity)..."
  if ! codesign --force --deep --sign "$identity" "$app" >/dev/null 2>&1; then
    echo "build_app: warning: codesign failed (use --skip-sign or set ISOMETATLAS_CODESIGN_IDENTITY)" >&2
  fi
fi

rm -rf "$output_dir/IsoMetAtlas.app"
ditto "$app" "$output_dir/IsoMetAtlas.app"

if [ "$make_dmg" = "1" ]; then
  command -v hdiutil >/dev/null 2>&1 || fail "hdiutil is required for DMG creation (use --no-dmg to skip)"
  rm -f "$dmg"
  echo "Creating DMG: $dmg"
  hdiutil create -volname "IsoMetAtlas $version" -srcfolder "$output_dir/IsoMetAtlas.app" -ov -format UDZO "$dmg" >/dev/null
  echo "Built DMG: $dmg"
fi

du -sh "$output_dir/IsoMetAtlas.app" "$dmg" 2>/dev/null || true
echo "Built macOS app: $output_dir/IsoMetAtlas.app"
