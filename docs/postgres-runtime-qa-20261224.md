# PostgreSQL runtime QA + compose status (2026-12-24)

## Verified: PostgreSQL metadata store with local API binary

Docker daemon was started via Colima (`colima start --cpu 2 --memory 2
--disk 60`). The Docker CLI in this environment has **no Compose plugin**
(`docker compose version` → `docker: unknown command: docker compose`;
no standalone `docker-compose`), so `deploy/docker-compose.yml` itself could
not be brought up with compose.

A cached PostgreSQL image was available:
`docker.m.daocloud.io/library/postgres:16-alpine`.

Procedure:

```sh
docker run -d --name isometatlas-pg-qa \
  -e POSTGRES_DB=isometatlas -e POSTGRES_USER=isometatlas -e POSTGRES_PASSWORD=isometatlas \
  -p 127.0.0.1:55432:5432 docker.m.daocloud.io/library/postgres:16-alpine
# local Go API (latest binary) against that DB, separate data dir/port:
<build-root>/bin/isometatlas-api \
  --addr 127.0.0.1:18080 --data-dir <temp> \
  --engine-bin <build-root>/bin/imat-engine --web-dir <build-root>/web-dist \
  --db-url "postgres://isometatlas:isometatlas@127.0.0.1:55432/isometatlas?sslmode=disable"
```

Observed:

- PostgreSQL became `pg_isready` ready;
- API `/api/health` → `{"service":"isometatlas-api","status":"ok","version":"0.1.0"}`;
- initial `/api/projects` → `{"projects":[]}` (empty store, no demo seed);
- `POST /api/projects` created `proj-20261224-155040-65b` (`PG QA project`);
  `/api/projects` and a direct `psql` query both returned
  `proj-20261224-155040-65b|PG QA project`;
- schema auto-migration created 9 tables in `public` (information_schema count);
- `DELETE /api/projects/{id}` returned `{deleted, jobs_deleted: 0,
  project_id, project_name, referencing_releases: 0, runs_deleted: 0}` and
  `/api/projects` returned empty again;
- API stopped via SIGTERM, container was removed, temp data dir removed.

## Not verified: full `deploy/Dockerfile` / compose stack

- `docker compose -f deploy/docker-compose.yml config` could not run because
  the Compose plugin is not installed in this environment.
- `docker pull node:22-bookworm-slim` from Docker Hub failed with an i/o
  timeout (`dial tcp 108.160.167.159:443: i/o timeout`) after 30 s; the
  Dockerfile base images (`node:22-bookworm-slim`, `rust:1.88-bookworm`,
  `golang:1.24-bookworm`, `debian:bookworm-slim`) are not cached locally.
  Therefore `docker compose up -d --build` was not built/run here and remains
  NOT VERIFIED.
- The local Colima daemon was stopped again after QA (`colima stop`) to restore
  the machine's prior state.

## Summary

- PostgreSQL 16 runtime path for project CRUD + schema migration: **verified**
  with the API binary and cached image.
- Compose orchestration + Dockerfile image build: **not verified** (blocked by
  missing compose plugin and blocked Docker Hub registry access in this
  environment).
