# Optional API token authentication — 2026-12-25

## Purpose and boundaries

Adds an **opt-in single shared-secret gate** for server deployments
(`--api-token` / `ISOMETATLAS_API_TOKEN`). Empty token preserves the default
local/trusted-network behavior (desktop app, local dev, existing tests).

This is authentication only — **not** multi-tenancy, per-user accounts, roles,
per-project ACLs or audit identities. Reviewers/reviewers in curation remain
free-text labels. Without TLS and a long random token it should not be exposed
beyond a trusted network.

## Server behavior (`backend/internal/api/auth.go`, `server.go`)

- `api.New(manager, webDir, api.Options{APIToken: token})`; CLI flag
  `--api-token`, env `ISOMETATLAS_API_TOKEN` (empty disables auth).
- When enabled:
  - public: static shell (`/`, `/assets/...`), `GET /api/health`,
    `GET /api/auth/status`, `POST /api/auth/login`, `POST /api/auth/logout`;
  - all other `/api/*` require either
    - `Authorization: Bearer <token>`, or
    - the `isometatlas_session` cookie created by login;
  - missing/invalid credentials → `401 {"error":"authentication required"}`
    with `WWW-Authenticate: Bearer realm="isometatlas"`;
  - static files stay reachable so the SPA can render the token gate; no
    business data is served without auth.
- `GET /api/auth/status` → `{auth_required: bool, authenticated: bool}`
  (computed from the configured token + current cookie/header).
- `POST /api/auth/login` body `{token}`:
  - disabled auth → `200 {auth_required:false, authenticated:true}`;
  - wrong/empty token → `401 invalid API token`;
  - correct token → creates a random 32-byte hex session ID (opaque, not the
    token), stores SHA-256 of the token only for constant-time comparison,
    responds `200 {auth_required:true, authenticated:true}` and sets
    `Set-Cookie: isometatlas_session=<64 hex>; Path=/; Max-Age=2592000;
    HttpOnly; SameSite=Strict` (+ `Secure` when `r.TLS != nil` or
    `X-Forwarded-Proto: https`).
  - malformed JSON → 400.
- `POST /api/auth/logout` deletes the server-side session for the cookie,
  clears the cookie (`Max-Age=-1`), returns `{ok:true}`.
- Sessions are in-memory with 30-day expiry; restarting the API logs everyone
  out. Expired sessions are pruned on new logins.
- CORS for `http://localhost:5173` / `http://127.0.0.1:5173` now allows
  `Authorization` header and `Access-Control-Allow-Credentials: true`;
  preflight `OPTIONS` is handled before auth.

## UI (`web/src/components/AuthGate.vue`)

- Wraps the Live Workbench in both `App.vue` (dev/legacy shell) and
  `release/ReleaseApp.vue`.
- On mount calls `GET /api/auth/status`:
  - auth disabled or already authenticated → renders Workbench immediately;
  - `auth_required && !authenticated` → token gate card (`input type=password`,
    autocomplete `current-password`, disabled Continue until non-empty);
  - request failure → error card with Retry.
- Login calls `POST /api/auth/login {token}`; token is not stored in
  localStorage/body and input is cleared on success. Wrong token shows the
  server error `invalid API token` and stays on the gate.
- When auth is enabled, a floating **Sign out** button calls logout and returns
  to the gate.
- `api.js` sends `credentials: 'include'` so the HttpOnly cookie works
  same-origin and in CORS dev setups; added `authStatus`, `login`, `logout`.
- 390 px layout: centered card 362 px wide, no page horizontal overflow.

## Deployment integration

- `deploy/entrypoint.sh`: when `ISOMETATLAS_API_TOKEN` is non-empty adds
  `--api-token "$ISOMETATLAS_API_TOKEN"`.
- `deploy/docker-compose.yml`: forwards `ISOMETATLAS_API_TOKEN` into the API
  container (empty by default).
- `packaging/macos/launcher.sh`: same optional pass-through for desktop runs;
  desktop default remains unauthenticated.
- Example:

  ```sh
  export ISOMETATLAS_API_TOKEN="$(openssl rand -hex 32)"
  # UI prompts for the token; scripts use:
  curl -H "Authorization: Bearer $ISOMETATLAS_API_TOKEN" http://127.0.0.1:8080/api/projects
  ```

## Verification (2026-12-25, osx-arm64)

- Go tests (`auth_test.go`):
  - default (empty token): status says `auth_required:false,
    authenticated:true`, `/api/projects` 200, login/logout no-op success;
  - token enabled with temp static web dir: `/api/health` 200 and `/` shell 200
    without auth; `/api/projects` 401 + Bearer challenge; status reports
    required/not authenticated; bogus session cookie / wrong Bearer 401; wrong
    login 401; empty token 401; missing body 400; valid Bearer 200; valid login
    200 sets cookie with `HttpOnly`, `SameSite=Strict`, `Path=/`; cookie session
    can GET/POST `/api/projects`; logout clears session; old session cookie
    value reused after logout → 401;
  - CORS preflight `OPTIONS` with credentials + Authorization → 204 with
    allow-origin, allow-credentials and allow-headers `Authorization`.
- `go test ./...`, `go vet ./...` pass; `bash web/build.sh`: 26 web tests pass,
  dev + release build + `verify-release-dist` OK.
- Real QA server (`--api-token qa-token-2026`, port 18081, temp data dir,
  empty store, clean temp dir afterwards):
  - curl without token → 401 `{"error":"authentication required"}`; curl with
    `Authorization: Bearer qa-token-2026` → 200;
  - desktop 1440: gate heading `IsoMetAtlas requires an API token`, no sidebar,
    Continue disabled while empty, page width 1440/1440; health ok,
    `/api/projects` 401, status required/not authenticated; wrong token shows
    `invalid API token`, stays on gate; right token renders sidebar + Sign out;
    cookie `isometatlas_session` length 64, `httpOnly: true`,
    `sameSite: Strict`, `path: /`; page text does not contain the token;
    `/api/projects` now 200, status authenticated; reload keeps sidebar and no
    gate; Sign out returns gate and `/api/projects` 401;
  - the intentional wrong-token login produced two expected Chrome console
    "Failed to load resource: 401" network entries; no page errors;
  - mobile 390×844: gate `scrollWidth = clientWidth = 390`, card width 362,
    input font 12px, 0 console/page errors;
  - QA script/output/screenshots: `qa-tools/auth-ui.mjs`, `auth-ui.out`,
    `shots-redesign/auth-login-1440.png`, `auth-workbench-1440.png`,
    `auth-login-mobile-390.png`.
- Packaged app was rebuilt after auth/launcher changes (327 MB app, 121 MB DMG)
  and smoke-tested headlessly with `ISOMETATLAS_API_TOKEN=packaged-token-2026`:
  `/api/projects` without credentials → 401 `authentication required`, with
  `Authorization: Bearer packaged-token-2026` → 200 `{"projects":[]}`,
  `/api/auth/status` → `{auth_required:true, authenticated:false}`, `/` → 200
  and the bundled release JS contains the token-gate heading; SIGTERM stopped
  launcher/API and freed port 18765 (temp data dir removed).

## Remaining

Multi-tenancy/user accounts/RBAC, rate limiting/lockout, persistent sessions,
external OIDC/SAML, and a non-default desktop token UI are not implemented.
