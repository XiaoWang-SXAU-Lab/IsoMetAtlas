# Vue application

Status: **M4 scaffold implemented** — job dashboard with create, poll,
log, artifact and cancel controls. Feature-table and MS1/MS2 viewers are next.

The UI talks only to the Go API. It never reads OpenMS XML or mzML directly in
production.

## Develop

```bash
cd web
npm install
npm run dev
```

Vite proxies `/api` to `http://127.0.0.1:8080`. Start the Go API first:

```bash
backend/bin/isometatlas-api.exe --data-dir work/api \
  --engine-bin engine/target/release/imat-engine.exe \
  --web-dir web/dist
```

## Build and serve

```bash
npm run build
# from the project root
backend/bin/isometatlas-api.exe --addr 127.0.0.1:8080 \
  --data-dir work/api \
  --engine-bin engine/target/release/imat-engine.exe \
  --web-dir web/dist
```

Open `http://127.0.0.1:8080`. The Go static handler serves `web/dist` and falls
back to `index.html` for client-side routes.

## Current screens

- API health indicator;
- new job form:
  - Rust `associate_batch`;
  - OpenMS `openms_featurefinder` with noise/ppm/FWHM/SNR, polarity, workers,
    threads;
- job list with status badges;
- job detail: timestamps, exit code, run directory, artifacts, live log,
  cancellation.

## Next

- upload/register mzML and sample metadata;
- feature table browser backed by Go-normalized Parquet/CSV;
- MS1/MS2 assignment viewer with `unique / shared_best_owner /
  shared_non_owner / ambiguous / no_feature` filters;
- ECharts views for feature networks and annotation evidence.
