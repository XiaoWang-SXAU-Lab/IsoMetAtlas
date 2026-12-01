# Building IsoMetAtlas

## Toolchains

- Rust stable with edition-2024 support; keep `engine/Cargo.lock`.
- Go 1.24+; the current backend uses the standard library.
- Node.js 22+ and npm; keep `web/package-lock.json`.
- Python 3.11+ for internal scripts and comparisons.
- OpenMS 3.6.0: Docker (`quay.io/biocontainers/openms:3.6.0--hc52dbad_0`) for development, or a native osx-arm64 bundle for packaged builds. Unit tests and the frontend build run without either.

## Windows / PowerShell

Run commands from the indicated directory. The GNU Rust target needs MinGW tools including gcc, dlltool and as. `engine/build.ps1` discovers an existing WinLibs installation; it does not install it. Cargo configuration is directory-sensitive: run from `engine/`, rather than assuming a root-level `--manifest-path` command loads its `.cargo/config.toml`.

```powershell
# From the repository root
Push-Location engine
powershell -ExecutionPolicy Bypass -File .\build.ps1
Pop-Location
powershell -ExecutionPolicy Bypass -File .\backend\build.ps1
Push-Location web
npm ci
npm run build
Pop-Location
.\backend\bin\isometatlas-api.exe --addr 127.0.0.1:8080 --data-dir work/api --engine-bin engine/target/release/imat-engine.exe --web-dir web/dist
```

The backend build helper supports Go on PATH or an existing portable Go installation under LOCALAPPDATA/Programs/go/bin. If a tool is unavailable, configure the installed toolchain; do not reuse an unknown old executable as validation of current source.

## Linux

```sh
(cd engine && cargo test --locked && cargo build --release --locked)
(cd backend && go test ./... && go vet ./... && go build -trimpath -o bin/isometatlas-api ./cmd/isometatlas-api)
(cd web && npm ci && npm run build)
backend/bin/isometatlas-api --addr 127.0.0.1:8080 --data-dir work/api --engine-bin engine/target/release/imat-engine --web-dir web/dist
```

Open http://127.0.0.1:8080. The API serves `web/dist`; development Vite proxies `/api` to port 8080.

## macOS (Apple Silicon)

Verified on macOS 27 / arm64 with Homebrew rustup 1.99, Go 1.26, Node.js 25, Python 3.14 and Docker Desktop 4.40.

Homebrew's `rustup` is keg-only. Add it to the shell environment (`.zshenv` also covers non-interactive tools):

```sh
brew install rustup
echo 'export PATH="/opt/homebrew/opt/rustup/bin:$PATH"' >> ~/.zshenv
```

The OpenMS image is linux/amd64. Docker Desktop runs it through Rosetta or QEMU emulation:

```sh
open -a Docker
docker pull --platform linux/amd64 quay.io/biocontainers/openms:3.6.0--hc52dbad_0
docker run --rm --platform linux/amd64 quay.io/biocontainers/openms:3.6.0--hc52dbad_0 FeatureFinderMetabo --help >/dev/null
```

If the repository is outside Docker Desktop's shared folders, add it under **Settings → Resources → File Sharing**.

Vendor RAW conversion containers are Windows-oriented amd64 images. On Apple
Silicon the ThermoRawFileParser and ProteoWizard/Wine containers can abort
under emulation. Convert RAW on a Windows/Intel machine or with a native
converter, then process the mzML with the native arm64 OpenMS bundle.

Docker images live in Docker Desktop's VM disk. When the system disk is tight, move that disk image to an external APFS volume via **Settings → Resources → Advanced → Disk image location**, and keep the target folder outside the Synology Drive sync tree. The external volume must be mounted before Docker starts.

Install native Node dependencies and build; do not copy `node_modules` from another operating system:

```sh
(cd web && npm ci && npm run build)
```

Then build and start the API as in the Linux section, using `engine/target/release/imat-engine` without an `.exe` suffix:

```sh
(cd engine && cargo test --locked && cargo build --release --locked)
(cd backend && go test ./... && go vet ./... && go build -trimpath -o bin/isometatlas-api ./cmd/isometatlas-api)
backend/bin/isometatlas-api --addr 127.0.0.1:8080 --data-dir work/api --engine-bin engine/target/release/imat-engine --web-dir web/dist
```

A one-sample `neg:QC_01` run through the Mac API produced 26,130 features, 3,097 assigned MS2 scans and 4,675 `no_feature` scans, matching the earlier baseline.

### Native OpenMS bundle (no Docker for users)

Build a relocatable OpenMS environment and start the API with `--openms-root`:

```sh
./packaging/macos/build_openms_bundle.sh \
  --output /Volumes/HubDisk/DockerDesktopData/openms-3.6.0 \
  --trim-tools

backend/bin/isometatlas-api \
  --data-dir work/api-native \
  --engine-bin engine/target/release/imat-engine \
  --openms-root /Volumes/HubDisk/DockerDesktopData/openms-3.6.0 \
  --web-dir web/dist
```

The API then executes OpenMS TOPP tools directly and does not invoke Docker.
Verified with Docker stopped: a one-sample `neg:QC_01` job succeeded in about
3 s with `"mode": "native"`, and the Rust association on its featureXML gave
the same 26,130 features / 3,097 assigned / 4,675 `no_feature` counts.
The runtime bundle is about 287 MB installed with `--trim-tools` (about 80 MB
compressed); OpenMS binaries use `@rpath`/`@loader_path/../lib`, so the bundle
is relocatable. See `packaging/macos/README.md` for the app layout, code
signing and notarization checklist.

## Checks without data or Docker

```sh
(cd engine && cargo test --locked)
(cd backend && go test ./... && go vet ./...)
python -m py_compile scripts/compare_assignment_runs.py scripts/compare_ms2_reference.py
(cd web && npm ci && npm run build)
```

For concurrency work also run `go test -race ./...` in backend where supported. Source CI runs these checks on Linux without Docker or experimental data.

## Inputs and outputs

Before executing jobs, adjust manifest/configuration paths to your own inputs. Example configurations contain historical workstation paths. Use a fresh output directory per run and retain manifests, parameters and hashes. RAW conversion is external; see `docs/decisions/0006-vendor-conversion-proteowizard.md`.

Do not synchronize build caches across operating systems. Keep `target/`, `node_modules/`, `dist/`, `bin/`, `work/`, review probes and local vendor tools outside version control.
