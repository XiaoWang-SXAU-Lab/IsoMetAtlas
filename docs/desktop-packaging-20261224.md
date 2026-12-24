# macOS desktop packaging (P2) — 2026-12-24

## Scope

Adds `packaging/macos/build_app.sh` + `packaging/macos/launcher.sh` to assemble
a native `IsoMetAtlas.app` and DMG from already-built local artifacts (release
web bundle, Go API, Rust engine, native OpenMS 3.6.0 bundle, relation configs,
licenses). Docker is not required by the packaged app.

## Build

```sh
export ISOMETATLAS_BUILD_ROOT="$HOME/Library/Caches/IsoMetAtlas-build/macos-arm64"
./web/build.sh          # produces web-dist + web-release-dist
./backend/build.sh      # produces $BUILD_ROOT/bin/isometatlas-api
./engine/build.sh       # produces $BUILD_ROOT/bin/imat-engine
./packaging/macos/build_app.sh
```

Options: `--build-root DIR`, `--openms-root DIR` (default
`~/Library/Caches/IsoMetAtlas/openms-3.6.0`), `--output-dir DIR` (default
`<build-root>/dist`), `--no-dmg`, `--skip-sign`. Environment:
`ISOMETATLAS_CODESIGN_IDENTITY` (default `-` ad-hoc).

The script:

- refuses missing binaries/web bundle/OpenMS bundle/relation configs;
- refuses a dev web bundle (`index.html` references `/src/main.js`) or any
  occurrence of legacy fixture markers (`P01092`, `CP26086`,
  `isometatlas.workbench.real.v1`) in the release web dist;
- stages under `<build-root>/app-stage/IsoMetAtlas.app`, copies local build
  artifacts with `ditto`, and copies small Synology-hosted repo files with
  `rsync`/`cp` (avoids `ditto` stalling on cloud-only files);
- generates `Icon` via `sips` + `iconutil` from `web/public/isometatlas-icon.png`
  (best effort);
- ad-hoc signs the app by default (`codesign --force --deep --sign -`), skips
  with `--skip-sign`; Developer ID signing/notarization remains a release
  requirement (see `packaging/macos/README.md`);
- creates `IsoMetAtlas-<version>-<arch>.dmg` with `hdiutil` (`UDZO`).

## App layout

```text
IsoMetAtlas.app/
  Contents/
    Info.plist                         CFBundleIdentifier org.isometatlas.app
    _CodeSignature/                    ad-hoc signature by default
    MacOS/
      IsoMetAtlas                      shell launcher (native API + browser)
      isometatlas-api                  Go API
      imat-engine                      Rust spectral/mirror/network/library engine
    Resources/
      app-icon.icns
      web-dist/                        release UI (no legacy/demo fixtures)
      configs/relations/               adduct/neutral-loss tables
      openms/                          native OpenMS 3.6.0 bundle
      licenses/
        LICENSE, THIRD_PARTY_NOTICES.md, README.md
        openms/OpenMS-LICENSES/, THIRDPARTY/, THIRD-PARTY-NOTICES.txt,
        openms/share-licenses/
        web/
```

## Launcher behavior

`Contents/MacOS/IsoMetAtlas`:

- starts `isometatlas-api` in native OpenMS mode (`--openms-root
  Resources/openms`, `--engine-bin Contents/MacOS/imat-engine`, `--web-dir
  Resources/web-dist`, `--configs-dir Resources/configs`);
- data dir defaults to `~/Library/Application Support/IsoMetAtlas` with an
  empty `libraries/` dir (no demo/test data seeded); log at
  `<data-dir>/api.log`;
- listens on `127.0.0.1:18765` by default (override
  `ISOMETATLAS_DESKTOP_PORT`; data/library dirs via `ISOMETATLAS_DATA_DIR` /
  `ISOMETATLAS_LIBRARY_DIR`);
- polls `/api/health` until ready, opens `http://127.0.0.1:18765/` in the
  default browser (disable with `ISOMETATLAS_NO_BROWSER=1` for QA);
  optionally passes `--api-token "$ISOMETATLAS_API_TOKEN"` when that env var is
  set (token gate UI appears; default unset = no auth);
- traps EXIT/INT/TERM to kill the API child and waits on it.

## Verification (2026-12-24, osx-arm64)

- `bash -n` both scripts; `./packaging/macos/build_app.sh` completed in ~10.7s:
  - `dist/IsoMetAtlas.app` 327 MB, `dist/IsoMetAtlas-0.1.0-arm64.dmg` 120 MB;
  - `hdiutil verify` reported checksum VALID;
  - Info.plist version `0.1.0`, bundle id `org.isometatlas.app`, icon,
    licenses (OpenMS LICENSES + THIRD-PARTY-NOTICES + share-licenses) and
    relation configs present;
  - ad-hoc signature `codesign -dv` shows `Signature=adhoc`; non-deep
    `codesign --verify --verbose=2` reports valid on disk and satisfies
    Designated Requirement (note: `--strict --deep` prints a spurious
    "No such file or directory" message in this environment but exits 0);
- launch test: `ISOMETATLAS_NO_BROWSER=1 ISOMETATLAS_DESKTOP_PORT=18765
  ISOMETATLAS_DATA_DIR=<temp>` launched the app launcher; `/api/health`
  returned ok v0.1.0, `/` returned 200 with IsoMetAtlas title, `/api/projects`
  returned `{"projects":[]}` (empty default store/no demo seed), api.log showed
  listening; SIGTERM stopped launcher and API, port 18765 free afterwards.
- Build artifacts are in the build root outside Git:
  `<build-root>/dist/IsoMetAtlas.app`, `IsoMetAtlas-0.1.0-arm64.dmg`.

## Not done / distribution caveats

- Developer ID signing + notarization + stapling are not performed here (ad-hoc
  only); public distribution requires the Developer ID flow in
  `packaging/macos/README.md` and `xcrun notarytool`.
- No GUI interactive smoke via Finder double-click was run; launcher was tested
  headlessly with `ISOMETATLAS_NO_BROWSER=1`. Gatekeeper prompts for an
  unsigned/ad-hoc downloaded app are expected.
- 59-sample data, libraries, conversion tools and vendor DLLs are not bundled;
  users supply mzML and optional canonical libraries.
