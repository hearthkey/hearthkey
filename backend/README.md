# Hearthkey server

The Hearthkey API server. Go, [chi](https://github.com/go-chi/chi) for routing, [pgx](https://github.com/jackc/pgx) for PostgreSQL, [goose](https://github.com/pressly/goose) for embedded SQL migrations, `log/slog` for logging.

Hearthkey is self-hosted secrets management; the web UI lives in [hearthkey/hearthkey-frontend](https://src.rnda.dev/hearthkey/hearthkey-frontend) and the CLI in [hearthkey/hearthkey-cli](https://src.rnda.dev/hearthkey/hearthkey-cli).

## Layout

```
cmd/hearthkey-server/   entry point: flags, signals, graceful shutdown
internal/auth/          Argon2id passwords, bearer tokens, login rate limit, setup/login/logout/password change
internal/config/        HEARTHKEY_* environment loading and validation
internal/crypto/        AES-256-GCM envelope (nonce ‖ ciphertext ‖ tag)
internal/db/            pgx pool, goose migrations (migrations/*.sql are embedded)
internal/httpx/         JSON response and error envelope helpers
internal/kms/           data keys: generated on first start, wrapped under the root key, unwrapped into memory
internal/logging/       slog setup
internal/model/         domain types mirroring the schema, key and allow-pattern validation
internal/secrets/       secrets service: scope, seal and open values, one audit log line per write
internal/server/        router, middleware, handlers
internal/store/         all SQL; allow-pattern checks are part of the queries
internal/testdb/        throwaway database for tests (imported by test files only)
internal/version/       build info set via -ldflags
internal/web/           serves the embedded web UI (dist/) or a placeholder page
```

## Run

Requires Go 1.26+ and Docker.

```sh
make env      # .env with a freshly generated root encryption key
make db       # PostgreSQL 18 in Docker
make run      # migrates, then listens on :8080
```

`make help` lists the rest (build, image, test, lint, migrate, psql, db-reset).

`make test` runs the unit tests. `make test-db` also runs the migration and schema tests against a throwaway `hearthkey_test` database in the Docker Postgres; they drop and recreate its schema, so `HEARTHKEY_TEST_DATABASE_URL` must never point at real data.

## API

Everything is under `/api/v1`, JSON in and out, camelCase fields, timestamps as RFC 3339 in UTC with millisecond precision. `GET /healthz` (liveness) and `GET /readyz` (database reachable) sit outside the prefix. Every other path serves the web UI.

| Method and path | Who | Purpose |
| --- | --- | --- |
| `GET /status` | anyone | Version, database and UI state, `setupRequired`, active `dataKeyVersion` |
| `POST /setup` | nobody yet | Create the admin user (`email`, `password`, `displayName`); 409 once any user exists. Returns a session |
| `POST /auth/login` | user | `email` and `password` → `token`, `expiresAt`, `user` |
| `POST /auth/identity/login` | identity | `clientId` and `clientSecret` → `accessToken`, `expiresIn`, `accessTokenMaxTTL`, `tokenType` (the fields Infisical's universal auth returns). Tokens last one hour and are not extended |
| `POST /auth/logout` | any token | Revoke the calling token, or every token of the caller with `{"everywhere": true}` |
| `GET /auth/me` | any token | Principal type, id, name; email for users, client id and allow patterns for identities |
| `PUT /auth/password` | user | `currentPassword`, `newPassword`; revokes the user's other sessions |
| `POST /auth/cli` | anyone | Start a browser login for the CLI: `{label}` → `id`, `secret`, `expiresAt`, `pollInterval`. At most 100 pending at once |
| `GET /auth/cli/{id}` | user | Describe a pending login for the approval page |
| `POST /auth/cli/{id}/approve` | user | Issue a fresh session for the CLI; returns it to the browser and stores it sealed for polling |
| `POST /auth/cli/{id}/deny` | user | Refuse the request |
| `POST /auth/cli/{id}/poll` | anyone | `{secret}` → `status` (pending, approved, denied, expired); an approved login hands over its token once and is deleted |
| `GET /secrets` | user, identity | Keys with comment, version and timestamps, no values. `?prefix=` filters. Identities see only what their allow patterns match |
| `GET /secrets/{key}` | user, identity | One secret with its value. `?version=N` reads history |
| `GET /secrets/{key}/versions` | user, identity | Who wrote each version and when, no values |
| `PUT /secrets/{key}` | user | `value`, optional `comment`. 201 on create, 200 on update. Writing the current value again is a no-op |
| `DELETE /secrets/{key}` | user | Soft delete; the key can be created again |
| `POST /secrets:export` | user, identity | `{"prefixes": [...]}` (empty means everything readable) → current values in one round trip |
| `GET /identities` | user | Every identity with its client id, allow patterns and last login |
| `POST /identities` | user | `name`, `allowPatterns` → the identity plus `clientSecret`, the only time it is returned |
| `GET /identities/{id}` | user | One identity |
| `PATCH /identities/{id}` | user | `name` and/or `allowPatterns`; tokens already issued see the new patterns on their next request |
| `POST /identities/{id}/rotate` | user | New `clientSecret`; the old one stops working, existing tokens live out their hour |
| `DELETE /identities/{id}` | user | Delete the identity and revoke its tokens |

Keys appear in paths with their slashes unescaped. Lists and exports return at most 1,000 rows and say `truncated` when they hit the cap. Every write logs one line naming the actor and the key.
The CLI logs in through the browser: it starts a login, opens `/cli-login?id=…&port=…` in the web UI, and the page hands the approved session to the CLI on its local port, or the CLI polls for it, or the user pastes it. Requests expire after ten minutes; an approved but unclaimed session is revoked when its request is swept.

Machine identities log in with a client id (a UUID) and a client secret, shown once at creation and on rotation and stored as an Argon2id hash like a password. An identity may read the secrets whose keys match its allow patterns (`jellyfin/*`, `shared/TZ`, `*`) and nothing else: no writes, no history of keys outside its patterns, no identity management. The pattern check is a SQL predicate on every read, so an out-of-scope key looks like a missing one.

Authenticated requests send `Authorization: Bearer <token>`. Tokens are opaque 32-byte random values; only their SHA-256 is stored, so revocation is immediate and a database leak yields nothing usable. User sessions last 12 hours from last use, up to 30 days from login. Passwords are Argon2id with the parameters embedded in the hash. Five failed logins for one email or client id within a minute answer 429 with `Retry-After`, and an unknown email costs the same time as a wrong password.

## Web UI

The UI is developed and released separately in [hearthkey/hearthkey-frontend](https://src.rnda.dev/hearthkey/hearthkey-frontend) and embedded into this binary at build time, so a release is one file. The pinned UI version lives in `FRONTEND_VERSION`.

```sh
make ui         # download that release into internal/web/dist (uses gh if installed, else curl)
make ui-local   # or build ../frontend from source and bundle that
make build      # embeds whatever is in internal/web/dist
make ui-clean   # back to the placeholder page
```

Without a bundled UI the server still runs and serves a placeholder page on non-API paths. `HEARTHKEY_STATIC_DIR` overrides the embedded UI with a directory on disk, which is handy when iterating on a frontend build. `GET /api/v1/status` reports the bundled UI version.

When the UI runs somewhere else, set `HEARTHKEY_WEB_URL` to its origin (for development, `http://localhost:5173` with `pnpm dev` in the frontend repo, which proxies `/api` back here). Non-API requests then redirect there, status reports it as `webUrl`, and the CLI opens its browser login links there.

Bumping the UI is a one-line change to `FRONTEND_VERSION` and a new server tag.

## Releasing

Push a tag like `v0.1.0`. The release workflow on Gitea downloads the pinned UI, runs the tests, publishes binaries for Linux and macOS with goreleaser to a Gitea release, and pushes a multi-arch image to `src.rnda.dev/hearthkey/hearthkey-backend` tagged with the version, `major.minor`, and `latest`. It needs two org secrets, `CI_USER` and `CI_TOKEN`: a personal access token with `read:repository` (to fetch the frontend release while that repo is private) and `write:package` (to push the image). Gitea's job token cannot do either, and is used only to create the release. Locally, `GITEA_TOKEN=... make ui` fetches the UI the same way.

Every push to `main` also publishes a development image tagged `dev` and `sha-<commit>`. It bundles the frontend's newest `main` build, which the frontend's CI publishes as the generic package `hearthkey-frontend` version `dev`; `GITEA_TOKEN=... make ui-dev` fetches the same build locally. A newer UI reaches the dev image on the next backend push, or by running this workflow by hand. `latest` is written only by tagged releases.

Deploy the image behind a TLS-terminating proxy such as Caddy, pointing everything at port 8080; the server needs no path-based routing in front of it.

## Conventions

- Configuration comes only from `HEARTHKEY_*` environment variables (see `.env.example`).
- Every API error is `{"error": {"code": "...", "message": "..."}}`, including 404 and 405. Codes in use: `invalid_request`, `unauthorized`, `invalid_credentials`, `forbidden`, `not_found`, `method_not_allowed`, `setup_complete`, `rate_limited`, `unavailable`, `internal_error`.
- Migrations are `internal/db/migrations/NNNNN_name.sql` with `-- +goose Up` / `-- +goose Down` sections, embedded in the binary and tracked in a `hearthkey_migrations` table. They run on startup unless `HEARTHKEY_AUTO_MIGRATE=false`.
- Encrypted values are AES-256-GCM blobs laid out as nonce ‖ ciphertext ‖ tag. `internal/crypto` has known-answer tests; changes there need line-by-line review.
- Key hierarchy: the root key (`HEARTHKEY_ROOT_ENCRYPTION_KEY`, or `_FILE` for Docker and systemd secrets) wraps a data key generated on first start and stored in `kms_keys`. Secret values are sealed under the data key with their key name as associated data. **A database backup is useless without the root key.** The server refuses to start, with a message naming the setting, if the root key does not unwrap the stored data key, and `GET /api/v1/status` reports the active data key version.
