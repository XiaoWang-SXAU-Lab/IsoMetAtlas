# Vue application

Status: **M4 scaffold implemented** — job dashboard with create, poll,
log, artifact and cancel controls. Feature-table and MS1/MS2 viewers are next.

The UI talks to the Go API; OpenMS XML and mzML are handled by the backend
services.

## Develop

Do not install `node_modules` in the Synology-synced checkout if the same tree
is opened on Windows and macOS. Use a platform-local source copy for Vite, or
reinstall after switching platforms; release builds must use `build.ps1` /
`build.sh`.

```bash
cd web
npm ci
npm run dev
```

Vite proxies `/api` to `http://127.0.0.1:8080`.

## Build and serve

The build scripts copy the web source into the platform build root, run
`npm ci`/`npm run build` there, and write `<build-root>/web-dist`:

```powershell
# Windows
cd web
powershell -ExecutionPolicy Bypass -File .\build.ps1
```

```bash
# macOS/Linux
cd web
./build.sh
```

Start the API with the same `ISOMETATLAS_BUILD_ROOT`; it serves
`<build-root>/web-dist` by default:

```bash
"$ISOMETATLAS_BUILD_ROOT/bin/isometatlas-api" --addr 127.0.0.1:8080 --data-dir work/api
```

Open `http://127.0.0.1:8080`. The Go static handler serves the built assets and
falls back to `index.html` for client-side routes. See `BUILDING.md` for the
build-root layout.

## Current screens

- API health indicator;
- new job form:
  - Rust `associate_batch`;
  - OpenMS `openms_featurefinder` with noise/ppm/FWHM/SNR, polarity, workers,
    threads;
  - Rust `isotope_pairing` from a consensus TSV;
  - Rust `ms2_mirror` from a pair CSV and assignment directory;
- job list with status badges;
- job detail: timestamps, exit code, run directory, artifacts, CSV/TSV table
  browser with paging and exact-value column filters, live log, cancellation.

## Next

- upload/register mzML and sample metadata;
- Parquet/feature-table browsing (the current evidence browser reads CSV/TSV);
- MS1/MS2 assignment viewer with `unique / shared_best_owner /
  shared_non_owner / ambiguous / no_feature` filters;
- ECharts views for feature networks and annotation evidence.
