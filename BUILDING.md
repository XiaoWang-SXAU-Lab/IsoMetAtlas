# Building IsoMetAtlas

## Toolchains

- Rust stable with edition-2024 support; keep `engine/Cargo.lock`.
- Go 1.24+; the current backend uses the standard library.
- Node.js 22+ and npm; keep `web/package-lock.json`.
- Python 3.11+ for internal scripts and comparisons.
- OpenMS 3.6.0 for actual feature detection. Existing container builders use `quay.io/biocontainers/openms:3.6.0--hc52dbad_0`.

No container is needed for unit tests or frontend compilation. User data, OpenMS, vendor converters and binary dependencies are not bundled.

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

## Linux / macOS

```sh
(cd engine && cargo test --locked && cargo build --release --locked)
(cd backend && go test ./... && go vet ./... && go build -trimpath -o bin/isometatlas-api ./cmd/isometatlas-api)
(cd web && npm ci && npm run build)
backend/bin/isometatlas-api --addr 127.0.0.1:8080 --data-dir work/api --engine-bin engine/target/release/imat-engine --web-dir web/dist
```

Open http://127.0.0.1:8080. The API serves `web/dist`; development Vite proxies `/api` to port 8080.

## Checks without data or Docker

```sh
(cd engine && cargo test --locked)
(cd backend && go test ./... && go vet ./...)
python -m py_compile scripts/compare_assignment_runs.py scripts/compare_ms2_reference.py
(cd web && npm run build)
```

For concurrency work also run `go test -race ./...` in backend where supported. Source CI runs these checks on Linux without Docker or experimental data; passing tests do not establish that unresolved review findings are fixed.

## Inputs and outputs

Before executing jobs, adjust manifest/configuration paths to your own inputs. Example configurations contain historical workstation paths. Use a fresh output directory per run and retain manifests, parameters and hashes. RAW conversion is external; see `docs/decisions/0006-vendor-conversion-proteowizard.md`.

Do not synchronize build caches across operating systems. Keep `target/`, `node_modules/`, `dist/`, `bin/`, `work/`, review probes and local vendor tools outside version control.
