# macOS packaging

IsoMetAtlas ships OpenMS inside the `.app`. Docker is used for development and
CI, but it is not part of the user-facing dmg.

## Build the app + DMG

Prerequisites: native OpenMS bundle (`packaging/macos/build_openms_bundle.sh`)
and built artifacts in the platform build root (`./engine/build.sh`,
`./backend/build.sh`, `./web/build.sh` — `web-release-dist` is required).

```sh
export ISOMETATLAS_BUILD_ROOT="$HOME/Library/Caches/IsoMetAtlas-build/macos-$(uname -m)"
./packaging/macos/build_app.sh
```

The script stages `IsoMetAtlas.app` under the build root and writes
`IsoMetAtlas-<version>-<arch>.dmg` to `<build-root>/dist/` by default. Options:
`--openms-root DIR`, `--build-root DIR`, `--output-dir DIR`, `--no-dmg`,
`--skip-sign`. `ISOMETATLAS_CODESIGN_IDENTITY` defaults to `-` (ad-hoc).
Details/verification: `../../docs/desktop-packaging-20261224.md`.

The launcher (`Contents/MacOS/IsoMetAtlas`) starts the bundled API in native
OpenMS mode on `127.0.0.1:18765` (override `ISOMETATLAS_DESKTOP_PORT`), uses
`~/Library/Application Support/IsoMetAtlas` as the default empty data dir with
an empty `libraries/` folder, opens the browser (disable with
`ISOMETATLAS_NO_BROWSER=1`), logs to `<data-dir>/api.log`, and stops the API on
exit. Default desktop auth is disabled; if `ISOMETATLAS_API_TOKEN` is set in
the launch environment the launcher passes `--api-token` and the UI shows the
token gate (`docs/auth-token-20261225.md`).

## Bundle layout

```text
IsoMetAtlas.app/
  Contents/
    Info.plist
    MacOS/
      IsoMetAtlas                      shell launcher (API + browser + cleanup)
      isometatlas-api                  Go API
      imat-engine                      Rust engine binary
    Resources/
      app-icon.icns
      web-dist/                        release UI bundle (no legacy/demo fixtures)
      configs/relations/               adduct/neutral-loss relation tables
      openms/                          native OpenMS 3.6.0 (arm64)
      licenses/                        LICENSE, THIRD_PARTY_NOTICES.md, README.md
        openms/                        OpenMS LICENSES/THIRDPARTY/share-licenses
        web/
```

The Go API runs in native OpenMS mode:

```sh
isometatlas-api \
  --openms-root "IsoMetAtlas.app/Contents/Resources/openms" \
  --engine-bin  "IsoMetAtlas.app/Contents/Resources/engine/imat-engine" \
  --web-dir     "IsoMetAtlas.app/Contents/Resources/web"
```

In this mode the backend executes OpenMS TOPP tools directly. Docker is not
started, and users do not need Docker Desktop.

Vendor RAW conversion remains an external step. On Apple Silicon, the
Windows-oriented converter containers can abort under amd64 emulation; convert
RAW on a Windows/Intel machine or with a native converter, then feed mzML to
the app.

## Build the OpenMS bundle

On an Apple Silicon Mac with mamba/micromamba/conda:

```sh
./packaging/macos/build_openms_bundle.sh \
  --output /Volumes/HubDisk/DockerDesktopData/openms-3.6.0 \
  --trim-tools
```

The script creates an osx-arm64 environment from conda-forge/bioconda, removes
headers, package metadata and documentation, keeps the TOPP tools used by the
pipeline, and runs `FeatureFinderMetabo --help` as a smoke check. Its default
output is under `~/Library/Caches/IsoMetAtlas/`, outside the repository and the
Synology Drive sync tree; the conda package cache is kept next to it.

Measured on 2026-12-01:

| Bundle | Installed | Compressed |
|---|---:|---:|
| Full osx-arm64 OpenMS 3.6.0 environment | 416 MB | 103 MB |
| Runtime-only bundle (no include/docs/locale) | 321 MB | 89 MB |
| `--trim-tools` runtime bundle | 287 MB | 80 MB |
| Rust engine + Go API + Vue dist | 19 MB | ~19 MB |

Expect the final dmg to be in the 100–150 MB range, not gigabytes. OpenMS
binaries use `@rpath`/`@loader_path/../lib`, so the bundle is relocatable; the
runtime-only bundle was verified after copying it to a different path.

## Signing and notarization

Every Mach-O file inside the bundle must be signed before the app is signed:

```sh
find "IsoMetAtlas.app/Contents/Resources/openms" -type f \
  \( -perm -111 -o -name '*.dylib' \) -print0 |
  xargs -0 -n1 codesign --force --options runtime --timestamp \
    --sign "Developer ID Application: ..."

codesign --force --options runtime --timestamp --sign "Developer ID Application: ..." IsoMetAtlas.app
codesign --verify --deep --strict --verbose=2 IsoMetAtlas.app

hdiutil create -volname IsoMetAtlas -srcfolder IsoMetAtlas.app IsoMetAtlas.dmg
xcrun notarytool submit IsoMetAtlas.dmg --keychain-profile isometatlas --wait
xcrun stapler staple IsoMetAtlas.dmg
```

Add the OpenMS and dependency licenses to `THIRD_PARTY_NOTICES.md`. OpenMS is
BSD-3-Clause; the conda bundle also contains third-party libraries with their
own notices under `share/OpenMS/LICENSES` and package metadata.

## Native mode verification

```sh
BUILD_ROOT="$HOME/Library/Caches/IsoMetAtlas-build/macos-$(uname -m)"
export ISOMETATLAS_BUILD_ROOT="$BUILD_ROOT"
./engine/build.sh
./backend/build.sh
./web/build.sh
"$BUILD_ROOT/bin/isometatlas-api" \
  --data-dir work/api-native \
  --openms-root /Volumes/HubDisk/DockerDesktopData/openms-3.6.0 \
  --engine-bin "$BUILD_ROOT/bin/imat-engine" \
  --web-dir "$BUILD_ROOT/web-dist"
```

A one-sample `neg:QC_01` run through the API produced 26,130 features, 3,097
assigned MS2 scans and 4,675 `no_feature` scans, matching the Docker baseline.
The OpenMS job summary records `"mode": "native"`.
