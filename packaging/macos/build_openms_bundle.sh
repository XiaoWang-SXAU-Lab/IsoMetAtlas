#!/usr/bin/env bash
# Build a relocatable native macOS OpenMS environment for the IsoMetAtlas app.
#
# The resulting directory contains bin/, lib/ and share/OpenMS. Put it under
# IsoMetAtlas.app/Contents/Resources/openms and start the API with
# --openms-root pointing at it. Docker is not used by packaged builds.
set -euo pipefail

VERSION="${OPENMS_VERSION:-3.6.0}"
OUTPUT=""
CONDA_PKGS_DIRS="${CONDA_PKGS_DIRS:-}"
TRIM_TOOLS=0
KEEP_TOOLS="FeatureFinderMetabo MapAlignerPoseClustering FeatureLinkerUnlabeledKD TextExporter FileConverter"

usage() {
  cat <<EOF
Usage: $(basename "$0") [options]

  --output PATH    bundle directory (default: ~/Library/Caches/IsoMetAtlas/openms-$VERSION)
  --version VER    OpenMS version (default: $VERSION)
  --trim-tools     keep only the TOPP tools used by IsoMetAtlas
  --help           show this help

The default output lives under ~/Library/Caches, outside the repository and
the Synology Drive sync tree. Pass --output to build elsewhere.
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --output)
      OUTPUT="$2"
      shift 2
      ;;
    --version)
      VERSION="$2"
      shift 2
      ;;
    --trim-tools)
      TRIM_TOOLS=1
      shift
      ;;
    --help|-h)
      usage
      exit 0
      ;;
    *)
      echo "unknown argument: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [ -z "$OUTPUT" ]; then
  OUTPUT="${HOME}/Library/Caches/IsoMetAtlas/openms-${VERSION}"
fi

if [ "$(uname -s)" != "Darwin" ] || [ "$(uname -m)" != "arm64" ]; then
  echo "this builder targets macOS arm64" >&2
  exit 1
fi

if command -v mamba >/dev/null 2>&1; then
  CONDA_CREATE=(mamba create)
elif command -v micromamba >/dev/null 2>&1; then
  CONDA_CREATE=(micromamba create)
elif command -v conda >/dev/null 2>&1; then
  CONDA_CREATE=(conda create)
else
  echo "need mamba, micromamba or conda on PATH" >&2
  exit 1
fi

if [ -e "$OUTPUT" ]; then
  echo "output already exists: $OUTPUT" >&2
  echo "remove it or pass a new --output path" >&2
  exit 1
fi

if [ -z "$CONDA_PKGS_DIRS" ]; then
  CONDA_PKGS_DIRS="${OUTPUT}.conda-pkgs"
fi
mkdir -p "$(dirname "$OUTPUT")" "$CONDA_PKGS_DIRS"
echo "creating OpenMS $VERSION in $OUTPUT"
CONDA_PKGS_DIRS="$CONDA_PKGS_DIRS" "${CONDA_CREATE[@]}" \
  -y -p "$OUTPUT" \
  -c conda-forge -c bioconda \
  "openms=$VERSION"

# Keep the runtime payload, drop headers, package metadata and documentation.
rm -rf \
  "$OUTPUT/include" \
  "$OUTPUT/conda-meta" \
  "$OUTPUT/etc" \
  "$OUTPUT/sbin" \
  "$OUTPUT/share/doc" \
  "$OUTPUT/share/info" \
  "$OUTPUT/share/locale" \
  "$OUTPUT/share/man" \
  "$OUTPUT/share/terminfo" \
  "$OUTPUT/share/zoneinfo"

if [ "$TRIM_TOOLS" -eq 1 ]; then
  for path in "$OUTPUT"/bin/*; do
    [ -e "$path" ] || [ -L "$path" ] || continue
    [ -d "$path" ] && continue
    name="$(basename "$path")"
    keep=0
    for tool in $KEEP_TOOLS; do
      if [ "$name" = "$tool" ]; then
        keep=1
        break
      fi
    done
    if [ "$keep" -eq 0 ]; then
      rm -f "$path"
    fi
  done
fi

if [ ! -x "$OUTPUT/bin/FeatureFinderMetabo" ]; then
  echo "FeatureFinderMetabo missing from bundle: $OUTPUT" >&2
  exit 1
fi
"$OUTPUT/bin/FeatureFinderMetabo" --help >/dev/null 2>&1

echo "bundle ready: $OUTPUT"
du -sh "$OUTPUT"
echo "OpenMS applications:"
for tool in $KEEP_TOOLS; do
  [ -x "$OUTPUT/bin/$tool" ] && echo "  $tool"
done
