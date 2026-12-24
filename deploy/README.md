# Server deployment (PostgreSQL + Go API + Rust engine + Vue)

`deploy/docker-compose.yml` starts PostgreSQL and the all-in-one API image
(Go API + Rust engine + built Vue UI). Metadata is stored in PostgreSQL when
`ISOMETATLAS_DATABASE_URL` (or `--db-url`) is set; local desktop builds keep
using SQLite at `<data-dir>/isometatlas.db`.

## Quick start

1. Provide a **native OpenMS root** (layout `bin/`, `lib/`, `share/OpenMS`)
   at `../openms` (or set `ISOMETATLAS_OPENMS_ROOT` to its absolute path).
   Without it the API starts and project/sample/run APIs work, but OpenMS
   steps run in Docker mode and need a Docker daemon inside the API container.
2. Start the stack:

   ```sh
   cd deploy
   docker compose up -d --build
   curl http://127.0.0.1:8080/api/health
   ```

3. Open `http://127.0.0.1:8080/` (or `#/backend` for live projects).

The data volume is mounted at `/data` inside the API container (artifacts,
SQLite fallback and logs); project metadata goes to the `isometatlas-pgdata`
PostgreSQL volume. Default credentials are `isometatlas`/`isometatlas`; override
`POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` and
`ISOMETATLAS_DATABASE_URL` for real deployments.

## Notes

- `deploy/Dockerfile` builds the web bundle (Node, release edition via
  `npm run build:release` — no legacy/demo fixtures), `imat-engine` (Rust), the
  Go API, and copies the entrypoint that passes `--db-url` and, when present,
  `--openms-root /opt/openms`. The API data dir starts empty; no demo/test runs
  are seeded.
- PostgreSQL schema is created/migrated automatically on startup.
- The previous OpenMS-only sidecar service was replaced by the native OpenMS
  mount; Docker-mode OpenMS inside the API container is not enabled by default.
- Local desktop/trusted-network use needs no token (`--api-token` empty).
  For a shared server set `ISOMETATLAS_API_TOKEN` (or `--api-token`) to a long
  random secret: all `/api/*` business endpoints then require either a
  `Authorization: Bearer <token>` header or a session cookie obtained from
  `POST /api/auth/login {token}` in the UI; `/api/health` stays public and the
  shell loads to show the token gate. Sessions live in memory and expire after
  30 days. This is a single shared secret (authentication), not multi-tenancy
  or per-user authorization; terminate TLS at the proxy when exposing it.
  See `../docs/auth-token-20261225.md`.
