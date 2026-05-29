# StreamFlix — Implementation Plan

Production-style Go video streaming platform sourcing video from a Google Drive folder, with **Microsoft (Azure AD / Entra ID) OAuth login**, JWT cookies, watch history, and a Netflix-style UI rendered via Go HTML templates. Drive access uses a server-side Google API key against a link-public folder, so the two identity systems are decoupled — no Google login required for users.

## 1. Refinements over the original spec

| # | Refinement | Reason |
|---|-----------|--------|
| 1 | Drive listing 5-minute in-memory TTL cache | Avoid Drive API quota burn on every home-page load |
| 2 | `watch_count` increments only when `last_watched_at` older than 30 min | Stops one viewing session inflating count from each `opened` event |
| 3 | OAuth `state` stored in HMAC-signed short-lived cookie | CSRF-safe state without DB round-trip |
| 4 | `/health` pings DB with `ctx` timeout | Real liveness signal, not bare 200 |
| 5 | Graceful shutdown via `signal.NotifyContext` | Drain in-flight requests on SIGINT/SIGTERM |
| 6 | Frontend assets embedded via `go:embed`; dev mode reads disk when `APP_ENV=local` | Single-binary deploy, instant template edits in dev |
| 7 | `slog` JSON handler in non-local, text handler in local | Machine-parseable in prod, readable in dev |
| 8 | chi middleware stack: RequestID, RealIP, Recoverer, Logger | Standard hardening |
| 9 | Folder ID extractor regex handles desktop, mobile, and trailing-query Drive URLs | Spec includes `/mobile/folders/...?pli=1` |
| 10 | CSP header with `frame-src https://drive.google.com` | XSS hardening that still allows Drive iframe |
| 11 | Logout is `POST` + Origin/Referer same-origin check | Prevent CSRF logout |
| 12 | `001_init.sql` uses `CREATE TABLE IF NOT EXISTS` and `CREATE UNIQUE INDEX IF NOT EXISTS` — single `Exec` call on boot | Idempotent, no extra migration tool dependency |
| 13 | Repository interfaces defined in same package as implementation | Avoid over-abstraction; only one impl exists |
| 14 | Folder layout: `frontend/` lives inside `backend/` | Go `embed` cannot ascend `..` — confirmed with user |
| 15 | Drive API key (not OAuth) for listing the public folder | Folder is public per spec; key is simpler than service-account, and decouples Drive access from user identity (Microsoft) |
| 17 | Identity provider swapped to Microsoft Entra ID (was Google OAuth) | User-requested. Drive access path unchanged — still Google API key against public folder |
| 16 | Watch event API rate-limited per-user (10 req/sec, token bucket) | Defensive; client JS could spam progress events |

## 2. Project tree

```
Streamflix/
├── IMPLEMENTATION.md
├── README.md
├── Makefile
├── docker-compose.yml
├── .env.example
└── backend/
    ├── go.mod
    ├── Dockerfile
    ├── cmd/server/main.go
    ├── migrations/001_init.sql
    ├── frontend/
    │   ├── templates/
    │   │   ├── layout.html
    │   │   ├── login.html
    │   │   ├── home.html
    │   │   ├── watch.html
    │   │   ├── history.html
    │   │   └── error.html
    │   └── static/
    │       ├── css/styles.css
    │       └── js/app.js
    └── internal/
        ├── config/config.go
        ├── container/container.go
        ├── db/postgres.go
        ├── db/migrations.go
        ├── auth/jwt.go
        ├── auth/middleware.go
        ├── auth/microsoft_oauth.go
        ├── users/{model,repository,service}.go
        ├── sessions/{model,repository,service}.go
        ├── videos/{model,drive_client,service,handler}.go
        ├── history/{model,repository,service}.go
        └── web/{assets,render,handler,routes}.go
```

## 3. Dependency injection

Single `container.Container` struct, single constructor `container.New(ctx) (*Container, error)`. `main.go` only:

1. Loads `.env`
2. Calls `container.New(ctx)`
3. Mounts `web.Routes(c)` on `chi.Mux`
4. Starts `http.Server` with graceful shutdown

No global state. Handlers hold pointers to services. Services hold pointers to repos. Repos hold `*gorm.DB` (using `gorm.io/gorm` for all DB queries).

## 4. Auth flow (Microsoft Entra ID / Azure AD)

```
GET /auth/microsoft
  → generate random 32-byte state + PKCE code_verifier
  → set HMAC-signed cookies `oauth_state` and `pkce_verifier` (10 min TTL)
  → 302 → https://login.microsoftonline.com/{tenant}/oauth2/v2.0/authorize
          ?client_id=…&response_type=code&redirect_uri=…
          &scope=openid+profile+email+offline_access+User.Read
          &state=…&code_challenge=…&code_challenge_method=S256

GET /auth/microsoft/callback?code=…&state=…
  → verify state cookie HMAC
  → exchange code at https://login.microsoftonline.com/{tenant}/oauth2/v2.0/token
    with PKCE verifier (token not stored)
  → call Microsoft Graph GET https://graph.microsoft.com/v1.0/me
    → fields: id, mail|userPrincipalName, displayName
  → optional: GET /me/photo/$value → store as data URL or skip
  → users.UpsertByMicrosoftSub (oid claim)
  → sessions.Create(jwt_id=uuid, expires=now+6h, ip, ua)
  → mint JWT { user_id, email, name, jwt_id, exp }
  → set cookie `streamflix_token` (HttpOnly, SameSite=Lax, Secure=COOKIE_SECURE, MaxAge=6h)
  → 302 → /streamflix
```

Tenant strategy: env `MICROSOFT_TENANT_ID` accepts `common` (any work/school + personal MSA), `organizations`, `consumers`, or a specific tenant GUID. Default `common` for broadest sign-in.

`users.google_sub` column repurposed → renamed `ms_sub` in the migration; stores the Entra `oid` claim (stable per-tenant user GUID).

## 5. Middleware

`auth.RequireAuth(mode)` where mode is `web` (redirect) or `api` (401 JSON). Reads cookie, validates signature, looks up `jwt_id` in `login_sessions`, rejects if `revoked_at IS NOT NULL` or expired. Loads `users.User` into `r.Context()` keyed by `auth.userCtxKey`.

## 6. Drive client

```go
type DriveClient interface {
    ListVideos(ctx context.Context) ([]Video, error)
    GetVideo(ctx context.Context, fileID string) (*Video, error)
}
```

Implementation `googleDriveClient` uses `google.golang.org/api/drive/v3` with `option.WithAPIKey`. `ListVideos` query:

```
'<folderID>' in parents and trashed = false and mimeType contains 'video/'
```

Fields: `files(id,name,mimeType,thumbnailLink,webViewLink,createdTime,modifiedTime)`.
Result wrapped in 5-minute `sync.Mutex`-guarded TTL cache (`cachedDriveClient` decorator).

## 7. Watch tracking semantics

| Event | watch_history change | watch_events row |
|-------|----------------------|------------------|
| `opened` | upsert; if new row → set first/last; if existing → bump `last_watched_at`; if `last_watched_at` older than 30 min → `watch_count++` | `event_type=opened` |
| `progress` | update `last_position_seconds`, `last_watched_at` | `event_type=progress` |
| `completed` | set `completed=true`, `last_watched_at=now()` | `event_type=completed` |

Single SQL `INSERT ... ON CONFLICT (user_id, drive_file_id) DO UPDATE` for `opened`.

## 8. Templates

Layout uses `{{define "layout"}}…{{template "content" .}}…{{end}}` pattern. Each page defines `content`. Render helper parses each page+layout pair on startup (prod) or per-request (`APP_ENV=local`).

## 8a. Required environment variables

```
APP_NAME=StreamFlix
APP_ENV=local
APP_PORT=8080

DATABASE_URL=postgres://streamflix:streamflix@localhost:5432/streamflix?sslmode=disable

JWT_SECRET=change_me_super_secret
JWT_EXPIRY_HOURS=6
JWT_COOKIE_NAME=streamflix_token
COOKIE_SECURE=false

# Microsoft Entra ID (Azure AD) — user sign-in
MICROSOFT_TENANT_ID=common
MICROSOFT_CLIENT_ID=
MICROSOFT_CLIENT_SECRET=
MICROSOFT_REDIRECT_URL=http://localhost:8080/auth/microsoft/callback

# Google Drive — video source (server-side API key, public folder)
GOOGLE_DRIVE_FOLDER_URL=https://drive.google.com/drive/u/0/mobile/folders/1QNt9BfapWRl4jN9cr78Ng-tL37wHy9gM?pli=1
GOOGLE_DRIVE_FOLDER_ID=
GOOGLE_DRIVE_API_KEY=
```

`GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET` removed — no Google login flow anymore.

## 9. Build/run

```
# 1. Postgres
make docker-up

# 2. Configure secrets
cp .env.example .env
# fill: MICROSOFT_TENANT_ID (or leave 'common'),
#       MICROSOFT_CLIENT_ID, MICROSOFT_CLIENT_SECRET,
#       GOOGLE_DRIVE_API_KEY, JWT_SECRET

# 3. Resolve modules
cd backend && go mod tidy && cd ..

# 4. Run app (auto-migrates schema on boot)
make run

# Open http://localhost:8080
```

`make migrate-up` available for manual re-run; `make dev` runs with `APP_ENV=local` (text logs + on-disk template reload).

### Microsoft Entra app registration (one-time)

1. Azure Portal → **Microsoft Entra ID → App registrations → New registration**
2. Name: `StreamFlix Local`
3. Supported account types: pick — **Accounts in any organizational directory and personal Microsoft accounts** maps to `common` tenant
4. Redirect URI (Web): `http://localhost:8080/auth/microsoft/callback`
5. After create → copy **Application (client) ID** → `MICROSOFT_CLIENT_ID`
6. **Certificates & secrets → New client secret** → copy value → `MICROSOFT_CLIENT_SECRET`
7. **API permissions** → confirm `User.Read` (Microsoft Graph delegated) is present; grant admin consent if your tenant requires it
8. (Optional) **Authentication → ID tokens** checkbox enabled

### Google Drive setup (unchanged)

1. <https://console.cloud.google.com/apis/credentials> → **Create Credentials → API key**
2. Restrict key to **Google Drive API**
3. Drive folder → Share → **Anyone with the link → Viewer**
4. Paste folder URL or ID into `.env`

## 10. Limitations carried forward

- Drive iframe cross-origin → no real `currentTime` reading; `progress` event only fires if user manually trusts a custom player. Stub it; client JS sends `opened` reliably and `completed` on best-effort `pagehide`.
- Drive API key requires the folder to be public ("Anyone with the link"). Document in README.
- 6h JWT means refresh requires re-login. Acceptable per spec.

## 11. Out of scope (intentionally)

- HLS/DASH transcoding
- Comments, ratings, recommendations
- Admin UI for managing folders
- Multi-folder support (single env-driven folder)
- Refresh tokens / silent re-auth
